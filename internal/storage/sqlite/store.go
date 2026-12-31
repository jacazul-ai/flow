// Package sqlite provides the local project workflow store.
package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jacazul-ai/flow/internal/task"
	"github.com/jacazul-ai/flow/internal/uuiddisplay"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

// Store persists one project's workflow state in SQLite.
type Store struct {
	db            *sql.DB
	migrationInfo MigrationInfo
	uuidDisplay   uuiddisplay.Mode
}

// MigrationInfo describes the schema transition performed while opening a database.
type MigrationInfo struct {
	PreviousVersion int64
	CurrentVersion  int64
	UpgradeRequired bool
	// Created reports that the database file did not exist before Open.
	Created bool
}

// MigrationNotice receives a pending schema upgrade before it is applied.
type MigrationNotice func(MigrationInfo) error

// Open opens or creates a database and applies the current schema.
func Open(ctx context.Context, path string) (*Store, error) {
	return open(ctx, path, nil, uuiddisplay.Short)
}

// OpenWithMigrationNotice opens a database and reports required upgrades before applying them.
func OpenWithMigrationNotice(ctx context.Context, path string, notice MigrationNotice, display uuiddisplay.Mode) (*Store, error) {
	return open(ctx, path, notice, display)
}

func open(ctx context.Context, path string, notice MigrationNotice, display uuiddisplay.Mode) (*Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errors.New("database path is required")
	}
	databaseExists := false
	if _, err := os.Stat(path); err == nil {
		databaseExists = true
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("inspect database: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	// A transaction takes the write lock when it begins. A deferred one reads
	// first and fails, without waiting, when another process wrote meanwhile.
	db, err := sql.Open("sqlite", path+"?_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(1)

	store := &Store{db: db, uuidDisplay: display}
	if err := store.configure(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := store.migrate(ctx, databaseExists, notice); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// MigrationInfo returns the schema transition observed while opening the store.
func (s *Store) MigrationInfo() MigrationInfo {
	if s == nil {
		return MigrationInfo{}
	}
	return s.migrationInfo
}

// Close releases the database connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// GetOrCreateInitiative returns an initiative by project and name.
func (s *Store) GetOrCreateInitiative(ctx context.Context, input task.CreateInitiativeInput) (task.Initiative, error) {
	var initiative task.Initiative
	err := s.change(ctx, "create initiative", func(tx *sql.Tx) (err error) {
		initiative, err = getOrCreateInitiative(ctx, tx, input)
		return err
	})
	return initiative, err
}

// CreatePlan creates tasks chained in order, and their initiative when it is
// new. It creates all of them or nothing.
func (s *Store) CreatePlan(ctx context.Context, input task.CreateInitiativeInput, specs []task.CreateTaskInput) (task.Initiative, []task.Task, error) {
	var initiative task.Initiative
	created := make([]task.Task, 0, len(specs))
	err := s.change(ctx, "create plan", func(tx *sql.Tx) (err error) {
		initiative, err = getOrCreateInitiative(ctx, tx, input)
		if err != nil {
			return err
		}
		for index, spec := range specs {
			spec.InitiativeID = initiative.ID
			if index > 0 {
				spec.Dependencies = []string{created[index-1].ID}
			}
			current, err := createTask(ctx, tx, spec)
			if err != nil {
				return err
			}
			created = append(created, current)
		}
		return nil
	})
	if err != nil {
		return task.Initiative{}, nil, err
	}
	return initiative, created, nil
}

func getOrCreateInitiative(ctx context.Context, tx *sql.Tx, input task.CreateInitiativeInput) (task.Initiative, error) {
	if input.ProjectID == "" {
		return task.Initiative{}, errors.New("project ID is required")
	}

	initiative, err := findInitiative(ctx, tx, input.ProjectID, input.Name)
	if err == nil {
		return initiative, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return task.Initiative{}, fmt.Errorf("find initiative: %w", err)
	}
	// Only a new name is validated: an existing over-limit initiative must
	// still accept tasks.
	if err := task.ValidateInitiativeName(input.Name); err != nil {
		return task.Initiative{}, err
	}

	created := task.Initiative{
		ID:             newUUID(),
		ProjectID:      input.ProjectID,
		Name:           input.Name,
		Status:         task.InitiativeActive,
		ExternalTicket: input.ExternalTicket,
		Metadata:       input.Metadata,
	}
	metadataJSON, err := encodeInitiativeMetadata(created.Metadata)
	if err != nil {
		return task.Initiative{}, fmt.Errorf("encode initiative metadata: %w", err)
	}
	now := timestamp()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO initiatives
			(id, project_id, name, status, external_ticket, metadata_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, created.ID, created.ProjectID, created.Name, created.Status,
		created.ExternalTicket, metadataJSON, now, now)
	if err != nil {
		return task.Initiative{}, fmt.Errorf("create initiative: %w", err)
	}
	if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
		InitiativeID: created.ID,
		EventType:    "create",
		Property:     "name",
		NewValue:     created.Name,
		OccurredAt:   now,
	}); err != nil {
		return task.Initiative{}, err
	}
	return created, nil
}

// CreateTask persists a pending task and its dependency edges.
func (s *Store) CreateTask(ctx context.Context, input task.CreateTaskInput) (task.Task, error) {
	var created task.Task
	err := s.change(ctx, "create task", func(tx *sql.Tx) (err error) {
		created, err = createTask(ctx, tx, input)
		return err
	})
	return created, err
}

func createTask(ctx context.Context, tx *sql.Tx, input task.CreateTaskInput) (task.Task, error) {
	if err := validateTask(input); err != nil {
		return task.Task{}, err
	}
	bucket, err := task.NormalizeBucket(input.Bucket)
	if err != nil {
		return task.Task{}, err
	}
	if err := requireInitiative(ctx, tx, input.InitiativeID); err != nil {
		return task.Task{}, err
	}
	if err := requireDependencies(ctx, tx, input.Dependencies); err != nil {
		return task.Task{}, err
	}
	if !input.Mode.Valid() {
		return task.Task{}, fmt.Errorf("invalid task mode %d", input.Mode)
	}
	if err := validateStoredTags(input.Tags); err != nil {
		return task.Task{}, err
	}

	priority := strings.ToUpper(strings.TrimSpace(input.Priority))
	if priority == "" {
		priority = "M"
	}
	if priority != "L" && priority != "M" && priority != "H" {
		return task.Task{}, fmt.Errorf("invalid task priority %q", input.Priority)
	}

	created := task.Task{
		ID:           newUUID(),
		InitiativeID: input.InitiativeID,
		Bucket:       bucket,
		Description:  input.Description,
		Mode:         input.Mode,
		DueAt:        input.DueAt,
		Priority:     priority,
		Urgency:      input.Urgency,
		WaitUntil:    input.WaitUntil,
		Status:       task.Pending,
		Dependencies: append([]string(nil), input.Dependencies...),
		Tags:         task.NormalizeTags(input.Tags),
		Metadata:     input.Metadata,
	}
	metadataJSON, err := encodeTaskMetadata(created.Metadata)
	if err != nil {
		return task.Task{}, fmt.Errorf("encode task metadata: %w", err)
	}

	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(position), 0) + 1
		FROM tasks
		WHERE initiative_id = ?
	`, created.InitiativeID).Scan(&created.Position); err != nil {
		return task.Task{}, fmt.Errorf("allocate task position: %w", err)
	}

	now := timestamp()
	created.CreatedAt = now
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tasks
			(id, initiative_id, bucket, description, mode, status, outcome,
			 external_ticket, priority, urgency, wait_until, due_at,
			 task_mode_code, position, metadata_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, '', '', ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, created.ID, created.InitiativeID, created.Bucket, created.Description,
		legacyModeName(created.Mode), created.Status, created.Priority, created.Urgency,
		created.WaitUntil,
		created.DueAt, created.Mode, created.Position, metadataJSON, now, now); err != nil {
		return task.Task{}, fmt.Errorf("create task: %w", err)
	}
	if err := replaceTaskTags(ctx, tx, created.ID, created.Tags); err != nil {
		return task.Task{}, err
	}
	for _, dependencyID := range created.Dependencies {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO task_dependencies (task_id, depends_on_id)
			VALUES (?, ?)
		`, created.ID, dependencyID); err != nil {
			return task.Task{}, fmt.Errorf("create dependency: %w", err)
		}
	}
	if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
		TaskID:       created.ID,
		InitiativeID: created.InitiativeID,
		EventType:    "create",
		Property:     "description",
		NewValue:     created.Description,
		OccurredAt:   now,
	}); err != nil {
		return task.Task{}, err
	}
	if err := refreshInitiativeStatus(ctx, tx, created.InitiativeID); err != nil {
		return task.Task{}, err
	}
	return created, nil
}

// ListTasks returns project tasks, optionally filtered by initiative name.
func (s *Store) ListTasks(ctx context.Context, projectID string, initiativeName string) ([]task.Task, error) {
	if projectID == "" {
		return nil, errors.New("project ID is required")
	}

	query := `
		SELECT t.id, t.initiative_id, i.name, t.bucket, t.description,
		       t.status, t.outcome, t.external_ticket, t.created_at,
		       t.started_at, t.completed_at, t.disposition, t.due_at,
		       t.priority, t.urgency, t.wait_until, t.task_mode_code, t.position,
		       t.metadata_json,
		       (SELECT COUNT(*) FROM annotations a WHERE a.task_id = t.id)
		FROM tasks t
		JOIN initiatives i ON i.id = t.initiative_id
		WHERE i.project_id = ?
	`
	args := []any{projectID}
	if initiativeName != "" {
		query += " AND i.name = ?"
		args = append(args, initiativeName)
	}
	query += " ORDER BY t.position, t.created_at, t.id"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	var tasks []task.Task
	for rows.Next() {
		var current task.Task
		var status string
		var modeCode int64
		var metadataJSON string
		if err := rows.Scan(
			&current.ID,
			&current.InitiativeID,
			&current.InitiativeName,
			&current.Bucket,
			&current.Description,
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
			&modeCode,
			&current.Position,
			&metadataJSON,
			&current.AnnotationCount,
		); err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		current.ProjectID = projectID
		current.Status = task.Status(status)
		current.Mode = task.TaskMode(modeCode)
		current.Metadata, err = decodeTaskMetadata(metadataJSON)
		if err != nil {
			return nil, fmt.Errorf("decode task metadata: %w", err)
		}
		tasks = append(tasks, current)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close task rows: %w", err)
	}
	dependencies, err := s.listedDependencies(ctx, projectID, initiativeName)
	if err != nil {
		return nil, err
	}
	taskIDs := make([]string, 0, len(tasks))
	for _, current := range tasks {
		taskIDs = append(taskIDs, current.ID)
	}
	tags, err := listTaskTags(ctx, s.db, taskIDs)
	if err != nil {
		return nil, err
	}
	for index := range tasks {
		tasks[index].Dependencies = dependencies[tasks[index].ID]
		tasks[index].Tags = tags[tasks[index].ID]
	}
	task.ApplyUrgencyScores(tasks, time.Now().UTC())
	return tasks, nil
}

// listedDependencies loads, in one query, the dependencies of every task
// ListTasks selects with the same filter, keyed by task ID and sorted by the
// dependency ID like dependencies does for a single task.
func (s *Store) listedDependencies(ctx context.Context, projectID string, initiativeName string) (map[string][]string, error) {
	query := `
		SELECT d.task_id, d.depends_on_id
		FROM task_dependencies d
		JOIN tasks t ON t.id = d.task_id
		JOIN initiatives i ON i.id = t.initiative_id
		WHERE i.project_id = ?
	`
	args := []any{projectID}
	if initiativeName != "" {
		query += " AND i.name = ?"
		args = append(args, initiativeName)
	}
	query += " ORDER BY d.task_id, d.depends_on_id"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list dependencies: %w", err)
	}
	defer rows.Close()

	dependencies := make(map[string][]string)
	for rows.Next() {
		var taskID, dependencyID string
		if err := rows.Scan(&taskID, &dependencyID); err != nil {
			return nil, fmt.Errorf("scan dependency: %w", err)
		}
		dependencies[taskID] = append(dependencies[taskID], dependencyID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dependencies: %w", err)
	}
	return dependencies, nil
}

func (s *Store) configure(ctx context.Context) error {
	for _, statement := range []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure SQLite database: %w", err)
		}
	}
	return nil
}

func (s *Store) migrate(ctx context.Context, databaseExists bool, notice MigrationNotice) error {
	migrationFS, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}
	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		s.db,
		migrationFS,
		goose.WithLogger(goose.NopLogger()),
		goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(goMigrations()...),
	)
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}
	applied, supported, err := checkSchemaVersion(ctx, provider)
	if err != nil {
		return err
	}
	info := MigrationInfo{
		PreviousVersion: applied,
		CurrentVersion:  supported,
		UpgradeRequired: databaseExists && applied < supported,
		Created:         !databaseExists,
	}
	if info.UpgradeRequired && notice != nil {
		if err := notice(info); err != nil {
			return fmt.Errorf("announce schema upgrade: %w", err)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply database migrations: %w", err)
	}
	s.migrationInfo = info
	return nil
}

// checkSchemaVersion refuses a database a newer release already upgraded. The
// older binary cannot know what the newer migrations mean, so migrating down
// or writing through it would discard or corrupt the newer schema.
func checkSchemaVersion(ctx context.Context, provider *goose.Provider) (int64, int64, error) {
	applied, supported, err := provider.GetVersions(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("read database schema version: %w", err)
	}
	if applied > supported {
		return 0, 0, classified{class: ErrSchemaNewer, err: fmt.Errorf(
			"database schema version %d is newer than the %d this binary supports\n"+
				"ACTION: Upgrade jacazul to the release that wrote this database, "+
				"or point --database-path at a database this release understands.",
			applied, supported)}
	}
	return applied, supported, nil
}

func findInitiativeQuery() string {
	return `
		SELECT id, project_id, name, status, external_ticket, metadata_json
		FROM initiatives
		WHERE project_id = ? AND name = ?
	`
}

func findInitiative(ctx context.Context, db querier, projectID string, name string) (task.Initiative, error) {
	var initiative task.Initiative
	var status string
	var metadataJSON string
	err := db.QueryRowContext(ctx, findInitiativeQuery(), projectID, name).Scan(
		&initiative.ID,
		&initiative.ProjectID,
		&initiative.Name,
		&status,
		&initiative.ExternalTicket,
		&metadataJSON,
	)
	if err != nil {
		return initiative, err
	}
	initiative.Status = task.InitiativeStatus(status)
	initiative.Metadata, err = decodeInitiativeMetadata(metadataJSON)
	return initiative, err
}

func requireInitiative(ctx context.Context, db querier, initiativeID string) error {
	var exists int
	err := db.QueryRowContext(ctx,
		"SELECT 1 FROM initiatives WHERE id = ?", initiativeID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("initiative %q not found", initiativeID)
	}
	if err != nil {
		return fmt.Errorf("read initiative: %w", err)
	}
	return nil
}

func requireDependencies(ctx context.Context, db querier, dependencies []string) error {
	for _, dependencyID := range dependencies {
		if dependencyID == "" {
			return errors.New("dependency ID cannot be empty")
		}
		var exists int
		err := db.QueryRowContext(ctx,
			"SELECT 1 FROM tasks WHERE id = ?", dependencyID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("dependency %q not found", dependencyID)
		}
		if err != nil {
			return fmt.Errorf("read dependency: %w", err)
		}
	}
	return nil
}

func taskDependencies(ctx context.Context, db querier, taskID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT depends_on_id
		FROM task_dependencies
		WHERE task_id = ?
		ORDER BY depends_on_id
	`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list dependencies: %w", err)
	}
	defer rows.Close()

	var dependencies []string
	for rows.Next() {
		var dependencyID string
		if err := rows.Scan(&dependencyID); err != nil {
			return nil, fmt.Errorf("scan dependency: %w", err)
		}
		dependencies = append(dependencies, dependencyID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dependencies: %w", err)
	}
	return dependencies, nil
}

func validateTask(input task.CreateTaskInput) error {
	if input.InitiativeID == "" {
		return errors.New("initiative ID is required")
	}
	return task.ValidateTaskTitle(input.Description)
}

func legacyModeName(mode task.TaskMode) string {
	if mode == task.ModeUnspecified {
		return ""
	}
	return mode.String()
}

func timestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func newUUID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(fmt.Sprintf("generate workflow UUID: %v", err))
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf(
		"%08x-%04x-%04x-%04x-%012x",
		bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16],
	)
}
