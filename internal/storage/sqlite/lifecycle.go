package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jacazul-ai/flow/internal/task"
)

// GetTask returns one task by its full ID. References written by a user go
// through FindTask, which keeps them inside their project.
func (s *Store) GetTask(ctx context.Context, taskID string) (task.Task, error) {
	return getTask(ctx, s.db, taskID)
}

// FindTask resolves a task reference inside one project: the full ID or an
// unambiguous prefix of it, in any case and without wildcards.
func (s *Store) FindTask(ctx context.Context, projectID string, reference string) (task.Task, error) {
	reference = strings.TrimSpace(reference)
	if projectID == "" || reference == "" {
		return task.Task{}, errors.New("project ID and task reference are required\nACTION: Pass a task UUID from 'jacazul-flow status'.")
	}
	matches, err := s.matchTaskIDs(ctx, projectID, reference)
	if err != nil {
		return task.Task{}, err
	}
	switch len(matches) {
	case 0:
		return task.Task{}, taskNotFoundError(reference)
	case 1:
		return s.GetTask(ctx, matches[0])
	}
	return task.Task{}, fmt.Errorf("task ID %q is ambiguous\nACTION: Use more characters of the UUID.", reference)
}

// matchTaskIDs returns at most two task IDs that start with the reference.
func (s *Store) matchTaskIDs(ctx context.Context, projectID string, reference string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id
		FROM tasks t
		JOIN initiatives i ON i.id = t.initiative_id
		WHERE i.project_id = ?
		  AND lower(substr(t.id, 1, length(?))) = lower(?)
		ORDER BY t.id
		LIMIT 2
	`, projectID, reference, reference)
	if err != nil {
		return nil, fmt.Errorf("resolve task ID: %w", err)
	}
	defer rows.Close()

	var matches []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan task ID: %w", err)
		}
		matches = append(matches, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task IDs: %w", err)
	}
	return matches, nil
}

func taskNotFoundError(reference string) error {
	return fmt.Errorf("task %q not found\nACTION: Run 'jacazul-flow status' to list the tasks of this project.", reference)
}

func getTask(ctx context.Context, db querier, taskID string) (task.Task, error) {
	if taskID == "" {
		return task.Task{}, errors.New("task ID is required")
	}
	var current task.Task
	var status string
	var modeCode int64
	var metadataJSON string
	err := db.QueryRowContext(ctx, `
		SELECT t.id, i.project_id, t.initiative_id, i.name, t.bucket, t.description,
		       t.task_mode_code, t.status, t.outcome, t.external_ticket,
		       t.created_at, t.started_at, t.completed_at, t.disposition, t.due_at,
		       t.priority, t.urgency, t.wait_until, t.position,
		       t.metadata_json,
		       (SELECT COUNT(*) FROM annotations a WHERE a.task_id = t.id)
		FROM tasks t
		JOIN initiatives i ON i.id = t.initiative_id
		WHERE t.id = ?
	`, taskID).Scan(
		&current.ID,
		&current.ProjectID,
		&current.InitiativeID,
		&current.InitiativeName,
		&current.Bucket,
		&current.Description,
		&modeCode,
		&status,
		&current.Outcome,
		&current.ExternalTicket,
		&current.CreatedAt,
		&current.StartedAt,
		&current.CompletedAt,
		&current.Disposition,
		&current.DueAt,
		&current.Priority,
		&current.Urgency,
		&current.WaitUntil,
		&current.Position,
		&metadataJSON,
		&current.AnnotationCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return task.Task{}, taskNotFoundError(taskID)
	}
	if err != nil {
		return task.Task{}, fmt.Errorf("read task: %w", err)
	}
	current.Mode = task.TaskMode(modeCode)
	current.Status = task.Status(status)
	current.Metadata, err = decodeTaskMetadata(metadataJSON)
	if err != nil {
		return task.Task{}, fmt.Errorf("decode task metadata: %w", err)
	}
	current.Dependencies, err = taskDependencies(ctx, db, current.ID)
	if err != nil {
		return task.Task{}, err
	}
	tags, err := listTaskTags(ctx, db, []string{current.ID})
	if err != nil {
		return task.Task{}, err
	}
	current.Tags = tags[current.ID]
	return current, nil
}

// ReadyTasks returns pending tasks that no dependency or wait date holds back.
func (s *Store) ReadyTasks(ctx context.Context, projectID string, initiativeName string) ([]task.Task, error) {
	tasks, err := s.ListTasks(ctx, projectID, "")
	if err != nil {
		return nil, err
	}
	ready := readyTasks(tasks)
	if initiativeName != "" {
		filtered := ready[:0]
		for _, current := range ready {
			if current.InitiativeName == initiativeName {
				filtered = append(filtered, current)
			}
		}
		ready = filtered
	}
	task.SortByUrgency(ready)
	return ready, nil
}

func readyTasks(tasks []task.Task) []task.Task {
	byID := task.ByID(tasks)
	now := time.Now()
	ready := make([]task.Task, 0, len(tasks))
	for _, current := range tasks {
		if current.Bucket != task.BucketActive || current.Status != task.Pending {
			continue
		}
		if task.ReadinessOf(current, byID, now) == task.ReadinessReady {
			ready = append(ready, current)
		}
	}
	return ready
}

// StartTask marks a ready task active.
func (s *Store) StartTask(ctx context.Context, taskID string) error {
	return s.changeTask(ctx, taskID, "start task", func(tx *sql.Tx, current task.Task) error {
		if current.Bucket != task.BucketActive {
			return fmt.Errorf("task %s is in %s bucket and cannot start", s.uuidDisplay.Format(current.ID), current.Bucket)
		}
		if current.Status == task.Completed {
			return s.completedTaskError(current.ID, "start")
		}
		if current.Status == task.Active {
			return nil
		}
		if current.Status != task.Pending {
			return fmt.Errorf("task %s cannot start from status %q", s.uuidDisplay.Format(current.ID), current.Status)
		}
		for _, dependencyID := range current.Dependencies {
			dependency, err := getTask(ctx, tx, dependencyID)
			if err != nil {
				return err
			}
			if !dependency.ReleasesDependents() {
				return fmt.Errorf(
					"task %s is blocked by %s\nACTION: Complete dependency %s first.",
					s.uuidDisplay.Format(current.ID), s.uuidDisplay.Format(dependency.ID), s.uuidDisplay.Format(dependency.ID),
				)
			}
		}
		now := timestamp()
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = ?, started_at = ?, updated_at = ?
			WHERE id = ?
		`, task.Active, now, now, current.ID); err != nil {
			return fmt.Errorf("start task: %w", err)
		}
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "start",
			Property:     "status",
			OldValue:     string(task.Pending),
			NewValue:     string(task.Active),
			OccurredAt:   now,
		}); err != nil {
			return err
		}
		return nil
	})
}

// RecordOutcome stores the required outcome annotation for a task.
func (s *Store) RecordOutcome(ctx context.Context, taskID string, outcome string) error {
	outcome = strings.TrimSpace(outcome)
	if outcome == "" {
		return errors.New("OUTCOME cannot be empty")
	}
	return s.changeTask(ctx, taskID, "record outcome", func(tx *sql.Tx, current task.Task) error {
		if current.Status == task.Completed {
			return s.completedTaskError(current.ID, "record an outcome")
		}

		now := timestamp()
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks SET outcome = ?, updated_at = ? WHERE id = ?
		`, outcome, now, current.ID); err != nil {
			return fmt.Errorf("record task outcome: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO annotations (task_id, kind, body, created_at)
			VALUES (?, 'OUTCOME', ?, ?)
		`, current.ID, outcome, now); err != nil {
			return fmt.Errorf("record outcome annotation: %w", err)
		}
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "outcome",
			Property:     "outcome",
			OldValue:     current.Outcome,
			NewValue:     outcome,
			OccurredAt:   now,
		}); err != nil {
			return err
		}
		return nil
	})
}

// CompleteTask completes a task after an outcome has been recorded.
func (s *Store) CompleteTask(ctx context.Context, taskID string) error {
	return s.changeTask(ctx, taskID, "complete task", func(tx *sql.Tx, current task.Task) error {
		if current.Status == task.Completed {
			return s.completedTaskError(current.ID, "complete")
		}
		if strings.TrimSpace(current.Outcome) == "" {
			return fmt.Errorf(
				"task %s cannot be completed without an OUTCOME record\nACTION: Run 'jacazul-flow outcome %s <message>' first.",
				s.uuidDisplay.Format(current.ID), s.uuidDisplay.Format(current.ID),
			)
		}
		now := timestamp()
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = ?, completed_at = ?, updated_at = ?
			WHERE id = ?
		`, task.Completed, now, now, current.ID); err != nil {
			return fmt.Errorf("complete task: %w", err)
		}
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "complete",
			Property:     "status",
			OldValue:     string(current.Status),
			NewValue:     string(task.Completed),
			OccurredAt:   now,
		}); err != nil {
			return err
		}
		if err := refreshInitiativeStatus(ctx, tx, current.InitiativeID); err != nil {
			return err
		}
		return nil
	})
}

// ReopenTask moves a completed task back to pending.
func (s *Store) ReopenTask(ctx context.Context, taskID string) error {
	return s.changeTask(ctx, taskID, "reopen task", func(tx *sql.Tx, current task.Task) error {
		if current.Status != task.Completed {
			return fmt.Errorf("task %s is not completed", s.uuidDisplay.Format(current.ID))
		}
		now := timestamp()
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = ?, completed_at = '', disposition = '', updated_at = ?
			WHERE id = ?
		`, task.Pending, now, current.ID); err != nil {
			return fmt.Errorf("reopen task: %w", err)
		}
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "reopen",
			Property:     "status",
			OldValue:     string(task.Completed),
			NewValue:     string(task.Pending),
			OccurredAt:   now,
		}); err != nil {
			return err
		}
		if err := refreshInitiativeStatus(ctx, tx, current.InitiativeID); err != nil {
			return err
		}
		return nil
	})
}

// DiscardTask completes a task with an auditable discard disposition.
func (s *Store) DiscardTask(ctx context.Context, taskID string) error {
	return s.changeTask(ctx, taskID, "discard task", func(tx *sql.Tx, current task.Task) error {
		if current.Status == task.Completed {
			return s.completedTaskError(current.ID, "discard")
		}

		const audit = "Task discarded: closed without completion."
		now := timestamp()
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = ?, disposition = 'discarded', outcome = ?,
			    completed_at = ?, updated_at = ?
			WHERE id = ?
		`, task.Completed, audit, now, now, current.ID); err != nil {
			return fmt.Errorf("discard task: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO annotations (task_id, kind, body, created_at)
			VALUES (?, 'OUTCOME', ?, ?)
		`, current.ID, audit, now); err != nil {
			return fmt.Errorf("record discard audit: %w", err)
		}
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "discard",
			Property:     "disposition",
			OldValue:     current.Disposition,
			NewValue:     "discarded",
			OccurredAt:   now,
		}); err != nil {
			return err
		}
		if err := refreshInitiativeStatus(ctx, tx, current.InitiativeID); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) completedTaskError(taskID string, operation string) error {
	displayID := s.uuidDisplay.Format(taskID)
	return fmt.Errorf(
		"task %s is already COMPLETED; cannot %s\nACTION: Use 'jacazul-flow amend %s ...' for metadata or 'jacazul-flow reopen %s' for more work.",
		displayID, operation, displayID, displayID,
	)
}
