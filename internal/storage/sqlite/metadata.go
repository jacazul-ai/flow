package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jacazul-ai/flow/internal/task"
)

// UpdateTaskMetadata amends the supplied non-nil task fields and the tags in
// one transaction.
func (s *Store) UpdateTaskMetadata(ctx context.Context, taskID string, update task.TaskMetadataUpdate) (task.Task, error) {
	var updated task.Task
	err := s.changeTask(ctx, taskID, "amend task", func(tx *sql.Tx, current task.Task) error {
		if err := amendTask(ctx, tx, current, update); err != nil {
			return err
		}
		var err error
		updated, err = getTask(ctx, tx, current.ID)
		return err
	})
	if err != nil {
		return task.Task{}, err
	}
	return updated, nil
}

func amendTask(ctx context.Context, tx *sql.Tx, current task.Task, update task.TaskMetadataUpdate) error {
	sets := make([]string, 0, 3)
	args := make([]any, 0, 5)
	if update.Description != nil {
		description := strings.TrimSpace(*update.Description)
		if err := task.ValidateTaskTitle(description); err != nil {
			return err
		}
		current.Metadata.Description = ""
		current.Metadata.Fixmes = nil
		metadataJSON, err := encodeTaskMetadata(current.Metadata)
		if err != nil {
			return fmt.Errorf("encode task metadata: %w", err)
		}
		sets = append(sets, "description = ?", "metadata_json = ?")
		args = append(args, description, metadataJSON)
	}
	if update.ExternalTicket != nil {
		sets = append(sets, "external_ticket = ?")
		args = append(args, strings.TrimSpace(*update.ExternalTicket))
	}
	if len(sets) == 0 && len(update.AddTags) == 0 && len(update.RemoveTags) == 0 {
		return errors.New("no task metadata fields supplied")
	}

	sets = append(sets, "updated_at = ?")
	now := timestamp()
	args = append(args, now, current.ID)
	query := fmt.Sprintf("UPDATE tasks SET %s WHERE id = ?", strings.Join(sets, ", "))
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("amend task metadata: %w", err)
	}
	if update.Description != nil {
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "update",
			Property:     "description",
			OldValue:     current.Description,
			NewValue:     strings.TrimSpace(*update.Description),
			OccurredAt:   now,
		}); err != nil {
			return err
		}
	}
	if update.ExternalTicket != nil {
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "update",
			Property:     "external_ticket",
			OldValue:     current.ExternalTicket,
			NewValue:     strings.TrimSpace(*update.ExternalTicket),
			OccurredAt:   now,
		}); err != nil {
			return err
		}
	}
	return updateTaskTags(ctx, tx, current.ID, update.AddTags, update.RemoveTags)
}

// SetInitiativeGoal persists the first-class goal text for one initiative.
func (s *Store) SetInitiativeGoal(ctx context.Context, projectID string, reference string, goal string) error {
	goal = strings.TrimSpace(goal)
	if goal == "" {
		return errors.New("initiative goal cannot be empty")
	}
	initiative, err := s.FindInitiativeReference(ctx, projectID, reference)
	if err != nil {
		return err
	}
	oldGoal := initiative.Metadata.Goal
	initiative.Metadata.Goal = goal
	metadataJSON, err := encodeInitiativeMetadata(initiative.Metadata)
	if err != nil {
		return fmt.Errorf("encode initiative metadata: %w", err)
	}
	now := timestamp()
	if _, err := s.db.ExecContext(ctx, `
		UPDATE initiatives SET metadata_json = ?, updated_at = ? WHERE id = ?
	`, metadataJSON, now, initiative.ID); err != nil {
		return fmt.Errorf("set initiative goal: %w", err)
	}
	return s.AppendHistoryEvent(ctx, task.HistoryEvent{
		InitiativeID: initiative.ID,
		EventType:    "update",
		Property:     "goal",
		OldValue:     oldGoal,
		NewValue:     goal,
		OccurredAt:   now,
	})
}

// RenameInitiative changes an initiative name within one project.
func (s *Store) RenameInitiative(ctx context.Context, projectID string, oldName string, newName string) error {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if projectID == "" || oldName == "" || newName == "" {
		return errors.New("project ID and initiative names are required")
	}
	initiative, err := s.FindInitiative(ctx, projectID, oldName)
	if err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}
	if err := task.ValidateInitiativeName(newName); err != nil {
		return err
	}

	var existingID string
	err = s.db.QueryRowContext(ctx, `
		SELECT id FROM initiatives WHERE project_id = ? AND name = ?
	`, projectID, newName).Scan(&existingID)
	if err == nil {
		return fmt.Errorf("initiative %q already exists", newName)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check initiative name: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin initiative rename: %w", err)
	}
	defer tx.Rollback()
	now := timestamp()
	if _, err := tx.ExecContext(ctx, `
		UPDATE initiatives SET name = ?, updated_at = ? WHERE id = ?
	`, newName, now, initiative.ID); err != nil {
		return fmt.Errorf("rename initiative: %w", err)
	}
	if err := renamePlansOfInterest(ctx, tx, projectID, oldName, newName); err != nil {
		return err
	}
	if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
		InitiativeID: initiative.ID,
		EventType:    "rename",
		Property:     "name",
		OldValue:     oldName,
		NewValue:     newName,
		OccurredAt:   now,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit initiative rename: %w", err)
	}
	return nil
}

// renamePlansOfInterest rewrites a renamed initiative in the plans of interest
// of every session of the project, the global focus included. Interests are
// stored by name, so an untouched list would keep pointing at the old one.
func renamePlansOfInterest(ctx context.Context, tx *sql.Tx, projectID string, oldName string, newName string) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT session_id, plans_of_interest_json FROM sessions WHERE project_id = ?
	`, projectID)
	if err != nil {
		return fmt.Errorf("read plans of interest: %w", err)
	}
	updates := make(map[string]string)
	for rows.Next() {
		var sessionID, encoded string
		if err := rows.Scan(&sessionID, &encoded); err != nil {
			rows.Close()
			return fmt.Errorf("scan plans of interest: %w", err)
		}
		var interests []string
		if err := json.Unmarshal([]byte(encoded), &interests); err != nil {
			rows.Close()
			return fmt.Errorf("decode plans of interest of session %s: %w", sessionID, err)
		}
		renamed, changed := renameInterest(interests, oldName, newName)
		if !changed {
			continue
		}
		data, err := json.Marshal(renamed)
		if err != nil {
			rows.Close()
			return fmt.Errorf("encode plans of interest of session %s: %w", sessionID, err)
		}
		updates[sessionID] = string(data)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("read plans of interest: %w", err)
	}
	for sessionID, encoded := range updates {
		if _, err := tx.ExecContext(ctx, `
			UPDATE sessions SET plans_of_interest_json = ?
			WHERE project_id = ? AND session_id = ?
		`, encoded, projectID, sessionID); err != nil {
			return fmt.Errorf("rename plans of interest of session %s: %w", sessionID, err)
		}
	}
	return nil
}

// renameInterest replaces oldName with newName once, keeping the list order
// and never listing newName twice.
func renameInterest(interests []string, oldName string, newName string) ([]string, bool) {
	if !slices.Contains(interests, oldName) {
		return interests, false
	}
	renamed := make([]string, 0, len(interests))
	for _, name := range interests {
		if name == oldName {
			name = newName
		}
		if slices.Contains(renamed, name) {
			continue
		}
		renamed = append(renamed, name)
	}
	return renamed, true
}

// SetTaskPriority changes the supported manual priority input used by the
// derived urgency calculator.
func (s *Store) SetTaskPriority(ctx context.Context, taskID string, priority string) error {
	priority = strings.ToUpper(strings.TrimSpace(priority))
	if priority != "L" && priority != "M" && priority != "H" {
		return fmt.Errorf("invalid task priority %q", priority)
	}
	return s.changeTask(ctx, taskID, "set task priority", func(tx *sql.Tx, current task.Task) error {
		now := timestamp()
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks SET priority = ?, updated_at = ? WHERE id = ?
		`, priority, now, current.ID); err != nil {
			return fmt.Errorf("set task priority: %w", err)
		}
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "priority",
			Property:     "priority",
			OldValue:     current.Priority,
			NewValue:     priority,
			OccurredAt:   now,
		}); err != nil {
			return err
		}
		return nil
	})
}

// SetTaskWait postpones readiness until the supplied normalized date.
func (s *Store) SetTaskWait(ctx context.Context, taskID string, waitUntil string) error {
	waitUntil = strings.TrimSpace(waitUntil)
	if waitUntil == "" {
		return errors.New("wait date is required")
	}
	return s.changeTask(ctx, taskID, "set task wait", func(tx *sql.Tx, current task.Task) error {
		now := timestamp()
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks SET wait_until = ?, updated_at = ? WHERE id = ?
		`, waitUntil, now, current.ID); err != nil {
			return fmt.Errorf("set task wait: %w", err)
		}
		if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "wait",
			Property:     "wait_until",
			OldValue:     current.WaitUntil,
			NewValue:     waitUntil,
			OccurredAt:   now,
		}); err != nil {
			return err
		}
		return nil
	})
}

// AddDependency adds a dependency edge between tasks in the same project and
// reports whether it was new. An edge that already exists is left as it is,
// without a second history event.
func (s *Store) AddDependency(ctx context.Context, taskID string, dependencyID string) (bool, error) {
	added := false
	err := s.changeDependency(ctx, taskID, dependencyID, func(tx *sql.Tx, current task.Task, dependency task.Task) error {
		if current.ID == dependency.ID {
			return errors.New("a task cannot depend on itself")
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO task_dependencies (task_id, depends_on_id)
			VALUES (?, ?)
			ON CONFLICT (task_id, depends_on_id) DO NOTHING
		`, current.ID, dependency.ID)
		if err != nil {
			return fmt.Errorf("add dependency: %w", err)
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("add dependency: %w", err)
		}
		if inserted == 0 {
			return nil
		}
		added = true
		return appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "block",
			Property:     "depends",
			NewValue:     dependency.ID,
			OccurredAt:   timestamp(),
		})
	})
	if err != nil {
		return false, err
	}
	return added, nil
}

// RemoveDependency removes one dependency edge between tasks.
func (s *Store) RemoveDependency(ctx context.Context, taskID string, dependencyID string) error {
	return s.changeDependency(ctx, taskID, dependencyID, func(tx *sql.Tx, current task.Task, dependency task.Task) error {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM task_dependencies
			WHERE task_id = ? AND depends_on_id = ?
		`, current.ID, dependency.ID); err != nil {
			return fmt.Errorf("remove dependency: %w", err)
		}
		return appendHistoryEvent(ctx, tx, task.HistoryEvent{
			TaskID:       current.ID,
			InitiativeID: current.InitiativeID,
			EventType:    "unblock",
			Property:     "depends",
			OldValue:     dependency.ID,
			OccurredAt:   timestamp(),
		})
	})
}

func (s *Store) changeDependency(ctx context.Context, taskID string, dependencyID string, change func(tx *sql.Tx, current task.Task, dependency task.Task) error) error {
	return s.changeTask(ctx, taskID, "change dependency", func(tx *sql.Tx, current task.Task) error {
		dependency, err := getTask(ctx, tx, dependencyID)
		if err != nil {
			return err
		}
		if current.ProjectID != dependency.ProjectID {
			return fmt.Errorf("tasks %s and %s belong to different projects", s.uuidDisplay.Format(current.ID), s.uuidDisplay.Format(dependency.ID))
		}
		return change(tx, current, dependency)
	})
}
