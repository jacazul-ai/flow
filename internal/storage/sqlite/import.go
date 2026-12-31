package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jacazul-ai/flow/internal/task"
)

// ApplyImport validates a bundle and persists it in one transaction. A bundle
// is a complete snapshot: it cannot refer to a record only the database has.
func (s *Store) ApplyImport(ctx context.Context, bundle task.ImportBundle) (task.ImportResult, error) {
	if err := bundle.Validate(); err != nil {
		return task.ImportResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return task.ImportResult{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return task.ImportResult{}, fmt.Errorf("begin import transaction: %w", err)
	}
	defer tx.Rollback()

	result := task.ImportResult{}
	if err := importInitiatives(ctx, tx, bundle, &result); err != nil {
		return task.ImportResult{}, err
	}
	if err := importTasks(ctx, tx, bundle, &result); err != nil {
		return task.ImportResult{}, err
	}
	if err := importDependencies(ctx, tx, bundle, &result); err != nil {
		return task.ImportResult{}, err
	}
	if err := importAnnotations(ctx, tx, bundle, &result); err != nil {
		return task.ImportResult{}, err
	}
	if err := importHistory(ctx, tx, bundle, &result); err != nil {
		return task.ImportResult{}, err
	}
	if err := importSessions(ctx, tx, bundle); err != nil {
		return task.ImportResult{}, err
	}
	if err := importSessionNotes(ctx, tx, bundle); err != nil {
		return task.ImportResult{}, err
	}
	if err := importIssues(ctx, tx, bundle, &result); err != nil {
		return task.ImportResult{}, err
	}
	if err := importOrigin(ctx, tx, bundle); err != nil {
		return task.ImportResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cache_entries WHERE project_id = ?`, bundle.ProjectID); err != nil {
		return task.ImportResult{}, fmt.Errorf("clear imported project cache: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return task.ImportResult{}, fmt.Errorf("commit import: %w", err)
	}
	return result, nil
}

// importInitiatives adds or replaces the initiatives.
func importInitiatives(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle, result *task.ImportResult) error {
	for _, initiative := range bundle.Initiatives {
		exists, err := initiativeExists(ctx, tx, initiative.ID, bundle.ProjectID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO initiatives
				(id, project_id, name, status, external_ticket, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET
				project_id = excluded.project_id,
				name = excluded.name,
				status = excluded.status,
				external_ticket = excluded.external_ticket,
				updated_at = excluded.updated_at
		`, initiative.ID, initiative.ProjectID, initiative.Name, initiative.Status,
			initiative.ExternalTicket, initiative.CreatedAt, initiative.UpdatedAt); err != nil {
			return fmt.Errorf("import initiative %s: %w", initiative.ID, err)
		}
		if !exists {
			result.Created++
		} else {
			result.Updated++
		}
	}
	return nil
}

// importTasks adds or replaces the tasks and their tags, and clears their old
// dependencies for importDependencies.
func importTasks(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle, result *task.ImportResult) error {
	for _, imported := range bundle.Tasks {
		bucket, err := task.NormalizeBucket(imported.Bucket)
		if err != nil {
			return fmt.Errorf("import task %s bucket: %w", imported.ID, err)
		}
		metadataJSON, err := encodeTaskMetadata(imported.Metadata)
		if err != nil {
			return fmt.Errorf("encode imported task %s metadata: %w", imported.ID, err)
		}
		exists, err := taskExists(ctx, tx, imported.ID, bundle.ProjectID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tasks
				(id, initiative_id, bucket, description, mode, status, outcome,
				 external_ticket, started_at, completed_at, disposition, due_at,
				 priority, urgency, wait_until, task_mode_code, position, metadata_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
				COALESCE(
					(SELECT position FROM tasks WHERE id = ?),
					(SELECT COALESCE(MAX(position), 0) + 1 FROM tasks WHERE initiative_id = ?)
				),
				?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET
				initiative_id = excluded.initiative_id,
				bucket = excluded.bucket,
				description = excluded.description,
				mode = excluded.mode,
				status = excluded.status,
				outcome = excluded.outcome,
				external_ticket = excluded.external_ticket,
				started_at = excluded.started_at,
				completed_at = excluded.completed_at,
				disposition = excluded.disposition,
				due_at = excluded.due_at,
				priority = excluded.priority,
				urgency = excluded.urgency,
				wait_until = excluded.wait_until,
				task_mode_code = excluded.task_mode_code,
				metadata_json = excluded.metadata_json,
				updated_at = excluded.updated_at
		`, imported.ID, imported.InitiativeID, bucket, imported.Description,
			legacyModeName(imported.Mode), imported.Status, imported.Outcome,
			imported.ExternalTicket, imported.StartedAt, imported.CompletedAt,
			imported.Disposition, imported.DueAt, imported.Priority, imported.Urgency,
			imported.WaitUntil, imported.Mode, imported.ID, imported.InitiativeID,
			metadataJSON, imported.CreatedAt, imported.UpdatedAt); err != nil {
			return fmt.Errorf("import task %s: %w", imported.ID, err)
		}
		if !exists {
			result.Created++
		} else {
			result.Updated++
		}
		if err := validateStoredTags(imported.Tags); err != nil {
			return fmt.Errorf("validate tags for task %s: %w", imported.ID, err)
		}
		if err := replaceTaskTags(ctx, tx, imported.ID, imported.Tags); err != nil {
			return err
		}
		result.Tags += len(task.NormalizeTags(imported.Tags))
		if _, err := tx.ExecContext(ctx, `DELETE FROM task_dependencies WHERE task_id = ?`, imported.ID); err != nil {
			return fmt.Errorf("replace task dependencies %s: %w", imported.ID, err)
		}
	}
	return nil
}

// importDependencies adds the edges between imported tasks.
func importDependencies(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle, result *task.ImportResult) error {
	for _, dependency := range bundle.Dependencies {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO task_dependencies (task_id, depends_on_id)
			VALUES (?, ?)
		`, dependency.TaskID, dependency.DependsOnID); err != nil {
			return fmt.Errorf("import dependency %s: %w", dependency.TaskID, err)
		}
		result.Dependencies++
	}
	return nil
}

// importAnnotations adds the annotations a previous import did not.
func importAnnotations(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle, result *task.ImportResult) error {
	for _, annotation := range bundle.Annotations {
		var exists int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM annotations
			WHERE task_id = ? AND kind = ? AND body = ? AND created_at = ?
		`, annotation.TaskID, annotation.Kind, annotation.Body, annotation.CreatedAt).Scan(&exists); err != nil {
			return fmt.Errorf("check annotation %s: %w", annotation.TaskID, err)
		}
		if exists > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO annotations (task_id, kind, body, created_at)
			VALUES (?, ?, ?, ?)
		`, annotation.TaskID, annotation.Kind, annotation.Body, annotation.CreatedAt); err != nil {
			return fmt.Errorf("import annotation %s: %w", annotation.TaskID, err)
		}
		result.Annotations++
	}
	return nil
}

// importHistory adds the events a previous import did not.
func importHistory(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle, result *task.ImportResult) error {
	for _, event := range bundle.History {
		initiativeID := event.InitiativeID
		if initiativeID == "" {
			var err error
			initiativeID, err = taskInitiativeID(ctx, tx, event.TaskID)
			if err != nil {
				return err
			}
		}
		eventID := event.ID
		if eventID == "" {
			eventID = newUUID()
		}
		recordedAt := event.RecordedAt
		if recordedAt == "" {
			recordedAt = timestamp()
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO workflow_history
				(id, task_id, initiative_id, source, source_event_id, sequence,
				 event_type, property, old_value, new_value, occurred_at, actor,
				 session_id, recorded_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (source, source_event_id) DO NOTHING
		`, eventID, nullableValue(event.TaskID), nullableValue(initiativeID),
			event.Source, event.SourceEventID, event.Sequence, event.EventType,
			event.Property, event.OldValue, event.NewValue, event.OccurredAt,
			event.Actor, event.SessionID, recordedAt); err != nil {
			return fmt.Errorf("import history event %s: %w", event.SourceEventID, err)
		}
		result.History++
	}
	return nil
}

// importSessions adds or replaces the session focus.
func importSessions(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle) error {
	for _, session := range bundle.Sessions {
		stackJSON, err := json.Marshal(session.State.TaskStack)
		if err != nil {
			return fmt.Errorf("encode imported session %s stack: %w", session.State.SessionID, err)
		}
		interestsJSON, err := json.Marshal(session.State.PlansOfInterest)
		if err != nil {
			return fmt.Errorf("encode imported session %s interests: %w", session.State.SessionID, err)
		}
		updatedAt := session.UpdatedAt
		if updatedAt == "" {
			updatedAt = timestamp()
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sessions
				(project_id, session_id, focused_initiative_id, focused_task_id,
				 task_stack_json, plans_of_interest_json, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (project_id, session_id) DO UPDATE SET
				focused_initiative_id = excluded.focused_initiative_id,
				focused_task_id = excluded.focused_task_id,
				task_stack_json = excluded.task_stack_json,
				plans_of_interest_json = excluded.plans_of_interest_json,
				updated_at = excluded.updated_at
		`, bundle.ProjectID, session.State.SessionID, session.State.InitiativeID,
			session.State.FocusedTaskID, string(stackJSON), string(interestsJSON), updatedAt); err != nil {
			return fmt.Errorf("import session %s: %w", session.State.SessionID, err)
		}
	}
	return nil
}

// importSessionNotes stores each legacy note as its session's first dump.
func importSessionNotes(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle) error {
	for _, note := range bundle.SessionNotes {
		if err := insertLegacySessionDump(ctx, tx, note.ProjectID, note.SessionID, note.Content, note.AcknowledgedAt, note.UpdatedAt); err != nil {
			return err
		}
	}
	return nil
}

// importIssues records what the operator has to review.
func importIssues(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle, result *task.ImportResult) error {
	for _, issue := range bundle.Issues {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO migration_issues (project_id, severity, message, created_at)
			VALUES (?, ?, ?, ?)
		`, bundle.ProjectID, issue.Severity, issue.Message, timestamp()); err != nil {
			return fmt.Errorf("persist migration issue: %w", err)
		}
		result.Issues++
	}
	return nil
}

// importOrigin records the legacy source, when the caller declared one.
func importOrigin(ctx context.Context, tx *sql.Tx, bundle task.ImportBundle) error {
	if bundle.OriginPath != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO migration_origins (project_id, origin_path, migrated_at)
			VALUES (?, ?, ?)
			ON CONFLICT (project_id) DO UPDATE SET
				origin_path = excluded.origin_path,
				migrated_at = excluded.migrated_at
		`, bundle.ProjectID, bundle.OriginPath, timestamp()); err != nil {
			return fmt.Errorf("record migration origin: %w", err)
		}
	}
	return nil
}

func initiativeExists(ctx context.Context, tx *sql.Tx, initiativeID string, projectID string) (bool, error) {
	var existingProject string
	err := tx.QueryRowContext(ctx, `SELECT project_id FROM initiatives WHERE id = ?`, initiativeID).Scan(&existingProject)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check imported initiative %s: %w", initiativeID, err)
	}
	if existingProject != projectID {
		return false, fmt.Errorf("initiative %s belongs to another project", initiativeID)
	}
	return true, nil
}

func taskInitiativeID(ctx context.Context, tx *sql.Tx, taskID string) (string, error) {
	var initiativeID string
	err := tx.QueryRowContext(ctx, "SELECT initiative_id FROM tasks WHERE id = ?", taskID).Scan(&initiativeID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("task %q not found", taskID)
	}
	if err != nil {
		return "", fmt.Errorf("read task initiative: %w", err)
	}
	return initiativeID, nil
}

func taskExists(ctx context.Context, tx *sql.Tx, taskID string, projectID string) (bool, error) {
	var existingProject string
	err := tx.QueryRowContext(ctx, `
		SELECT i.project_id
		FROM tasks t
		JOIN initiatives i ON i.id = t.initiative_id
		WHERE t.id = ?
	`, taskID).Scan(&existingProject)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check imported task %s: %w", taskID, err)
	}
	if existingProject != projectID {
		return false, fmt.Errorf("task %s belongs to another project", taskID)
	}
	return true, nil
}
