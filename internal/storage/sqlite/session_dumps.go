package sqlite

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jacazul-ai/flow/internal/task"
)

const sessionDumpEncoding = "gzip"

// CreateSessionDumpDraft creates the next immutable-history draft for a session.
func (s *Store) CreateSessionDumpDraft(ctx context.Context, projectID string, sessionID string, scope string, focusSummary string, content string) (task.SessionDump, error) {
	if projectID == "" || sessionID == "" || scope == "" {
		return task.SessionDump{}, errors.New("project ID, session ID, and scope are required")
	}
	if err := s.ensureSessionActive(ctx, projectID, sessionID); err != nil {
		return task.SessionDump{}, err
	}
	if strings.TrimSpace(content) == "" {
		return task.SessionDump{}, errors.New("session dump content is required")
	}
	latest, found, err := s.GetLatestSessionDump(ctx, projectID, sessionID, scope)
	if err != nil {
		return task.SessionDump{}, err
	}
	if found && latest.Status != task.SessionDumpRead {
		return task.SessionDump{}, fmt.Errorf("session dump is already pending for session %s in the %s scope\nACTION: Read and acknowledge the pending dump before creating another.", sessionID, scope)
	}

	blob, size, checksum, err := encodeSessionDump(content)
	if err != nil {
		return task.SessionDump{}, err
	}
	var sequence int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(sequence), 0) + 1
		FROM session_dumps
		WHERE project_id = ? AND session_id = ?
	`, projectID, sessionID).Scan(&sequence); err != nil {
		return task.SessionDump{}, fmt.Errorf("allocate session dump sequence: %w", err)
	}
	now := timestamp()
	dump := task.SessionDump{
		ID:              newUUID(),
		ProjectID:       projectID,
		SessionID:       sessionID,
		Scope:           scope,
		Sequence:        sequence,
		Status:          task.SessionDumpDraft,
		CreatedAt:       now,
		FocusSummary:    focusSummary,
		ContentEncoding: sessionDumpEncoding,
		Content:         []byte(content),
		ContentSize:     size,
		ContentSHA256:   checksum,
		UpdatedAt:       now,
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO session_dumps
			(id, project_id, session_id, scope, sequence, status, created_at,
			 delivered_at, acknowledged_at, focus_summary, content_encoding,
			 content_blob, content_size, content_sha256, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', '', ?, ?, ?, ?, ?, ?)
	`, dump.ID, dump.ProjectID, dump.SessionID, dump.Scope, dump.Sequence, dump.Status,
		dump.CreatedAt, dump.FocusSummary, dump.ContentEncoding, blob,
		dump.ContentSize, dump.ContentSHA256, dump.UpdatedAt)
	if err != nil {
		return task.SessionDump{}, fmt.Errorf("create session dump draft: %w", err)
	}
	return dump, nil
}

// FinalizeSessionDump seals a draft as the next pending dump.
func (s *Store) FinalizeSessionDump(ctx context.Context, projectID string, sessionID string, scope string, dumpID string, content string) (task.SessionDump, error) {
	dump, found, err := s.GetSessionDump(ctx, projectID, sessionID, scope, dumpID)
	if err != nil {
		return task.SessionDump{}, err
	}
	if !found {
		return task.SessionDump{}, fmt.Errorf("session dump %q not found", dumpID)
	}
	if dump.Status != task.SessionDumpDraft {
		return task.SessionDump{}, fmt.Errorf("session dump %s is not a draft", s.uuidDisplay.Format(dump.ID))
	}
	if strings.TrimSpace(content) == "" {
		return task.SessionDump{}, errors.New("finalized session dump content is required")
	}
	blob, size, checksum, err := encodeSessionDump(content)
	if err != nil {
		return task.SessionDump{}, err
	}
	now := timestamp()
	if _, err := s.db.ExecContext(ctx, `
		UPDATE session_dumps
		SET status = ?, content_blob = ?, content_size = ?, content_sha256 = ?, updated_at = ?
		WHERE id = ? AND project_id = ? AND session_id = ? AND status = ?
	`, task.SessionDumpPending, blob, size, checksum, now, dump.ID, projectID,
		sessionID, task.SessionDumpDraft); err != nil {
		return task.SessionDump{}, fmt.Errorf("finalize session dump: %w", err)
	}
	dump.Status = task.SessionDumpPending
	dump.Content = []byte(content)
	dump.ContentSize = size
	dump.ContentSHA256 = checksum
	dump.UpdatedAt = now
	return dump, nil
}

// GetLatestSessionDump returns the latest dump and its decoded content.
func (s *Store) GetLatestSessionDump(ctx context.Context, projectID string, sessionID string, scope string) (task.SessionDump, bool, error) {
	return s.getSessionDump(ctx, `
		SELECT id, project_id, session_id, scope, sequence, status, created_at,
		       delivered_at, acknowledged_at, focus_summary, content_encoding,
		       content_blob, content_size, content_sha256, updated_at
		FROM session_dumps
		WHERE project_id = ? AND session_id = ? AND scope = ?
		ORDER BY sequence DESC
		LIMIT 1
	`, projectID, sessionID, scope)
}

// GetLatestPendingSessionDump returns the current pending dump, if any.
func (s *Store) GetLatestPendingSessionDump(ctx context.Context, projectID string, sessionID string, scope string) (task.SessionDump, bool, error) {
	return s.getSessionDump(ctx, `
		SELECT id, project_id, session_id, scope, sequence, status, created_at,
		       delivered_at, acknowledged_at, focus_summary, content_encoding,
		       content_blob, content_size, content_sha256, updated_at
		FROM session_dumps
		WHERE project_id = ? AND session_id = ? AND scope = ? AND status = ?
		ORDER BY sequence DESC
		LIMIT 1
	`, projectID, sessionID, scope, task.SessionDumpPending)
}

// GetSessionDump returns one dump and its decoded content.
func (s *Store) GetSessionDump(ctx context.Context, projectID string, sessionID string, scope string, dumpID string) (task.SessionDump, bool, error) {
	resolvedID, err := s.resolveSessionDumpID(ctx, projectID, sessionID, scope, dumpID)
	if err != nil {
		return task.SessionDump{}, false, err
	}
	return s.getSessionDump(ctx, `
		SELECT id, project_id, session_id, scope, sequence, status, created_at,
		       delivered_at, acknowledged_at, focus_summary, content_encoding,
		       content_blob, content_size, content_sha256, updated_at
		FROM session_dumps
		WHERE project_id = ? AND session_id = ? AND scope = ? AND id = ?
	`, projectID, sessionID, scope, resolvedID)
}

func (s *Store) resolveSessionDumpID(ctx context.Context, projectID string, sessionID string, scope string, dumpID string) (string, error) {
	dumpID = strings.TrimSpace(dumpID)
	if len(dumpID) >= 36 || !isHexDumpID(dumpID) {
		return dumpID, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id
		FROM session_dumps
		WHERE project_id = ? AND session_id = ? AND scope = ? AND id LIKE ?
		ORDER BY id
		LIMIT 2
	`, projectID, sessionID, scope, dumpID+"%")
	if err != nil {
		return "", fmt.Errorf("resolve session dump %q: %w", dumpID, err)
	}
	defer rows.Close()

	var matches []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", fmt.Errorf("scan session dump reference: %w", err)
		}
		matches = append(matches, id)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("iterate session dump references: %w", err)
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("session dump reference %q is ambiguous\nACTION: Use the full dump UUID.", dumpID)
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return dumpID, nil
}

func isHexDumpID(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') && (char < 'A' || char > 'F') {
			return false
		}
	}
	return true
}

// DeliverLatestSessionDump marks and returns the latest pending dump.
func (s *Store) DeliverLatestSessionDump(ctx context.Context, projectID string, sessionID string, scope string) (task.SessionDump, bool, error) {
	if err := s.ensureSessionActive(ctx, projectID, sessionID); err != nil {
		return task.SessionDump{}, false, err
	}
	dump, found, err := s.GetLatestPendingSessionDump(ctx, projectID, sessionID, scope)
	if err != nil || !found {
		return dump, found, err
	}
	now := timestamp()
	if _, err := s.db.ExecContext(ctx, `
		UPDATE session_dumps SET delivered_at = ?, updated_at = ?
		WHERE id = ? AND project_id = ? AND session_id = ? AND status = ?
	`, now, now, dump.ID, projectID, sessionID, task.SessionDumpPending); err != nil {
		return task.SessionDump{}, false, fmt.Errorf("mark session dump delivered: %w", err)
	}
	dump.DeliveredAt = now
	dump.UpdatedAt = now
	return dump, true, nil
}

// AcknowledgeLatestSessionDump marks the latest pending dump as read.
func (s *Store) AcknowledgeLatestSessionDump(ctx context.Context, projectID string, sessionID string, scope string) (task.SessionDump, bool, error) {
	if err := s.ensureSessionActive(ctx, projectID, sessionID); err != nil {
		return task.SessionDump{}, false, err
	}
	dump, found, err := s.GetLatestPendingSessionDump(ctx, projectID, sessionID, scope)
	if err != nil || !found {
		return dump, found, err
	}
	now := timestamp()
	if _, err := s.db.ExecContext(ctx, `
		UPDATE session_dumps
		SET status = ?, acknowledged_at = ?, updated_at = ?
		WHERE id = ? AND project_id = ? AND session_id = ? AND status = ?
	`, task.SessionDumpRead, now, now, dump.ID, projectID, sessionID, task.SessionDumpPending); err != nil {
		return task.SessionDump{}, false, fmt.Errorf("acknowledge session dump: %w", err)
	}
	dump.Status = task.SessionDumpRead
	dump.AcknowledgedAt = now
	dump.UpdatedAt = now
	return dump, true, nil
}

// ListSessionDumps returns dump metadata in sequence order without payloads.
func (s *Store) ListSessionDumps(ctx context.Context, projectID string, sessionID string, scope string) ([]task.SessionDump, error) {
	return s.listSessionDumps(ctx, `
		SELECT id, project_id, session_id, scope, sequence, status, created_at,
		       delivered_at, acknowledged_at, focus_summary, content_encoding,
		       content_size, content_sha256, updated_at
		FROM session_dumps
		WHERE project_id = ? AND session_id = ? AND scope = ?
		ORDER BY sequence
	`, projectID, sessionID, scope)
}

// ListAllSessionDumps returns dump metadata for every project session.
func (s *Store) ListAllSessionDumps(ctx context.Context, projectID string) ([]task.SessionDump, error) {
	return s.listSessionDumps(ctx, `
		SELECT id, project_id, session_id, scope, sequence, status, created_at,
		       delivered_at, acknowledged_at, focus_summary, content_encoding,
		       content_size, content_sha256, updated_at
		FROM session_dumps
		WHERE project_id = ?
		ORDER BY created_at, session_id, sequence
	`, projectID)
}

func (s *Store) listSessionDumps(ctx context.Context, query string, args ...any) ([]task.SessionDump, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list session dumps: %w", err)
	}
	defer rows.Close()
	var dumps []task.SessionDump
	for rows.Next() {
		var dump task.SessionDump
		if err := rows.Scan(
			&dump.ID, &dump.ProjectID, &dump.SessionID, &dump.Scope, &dump.Sequence,
			&dump.Status, &dump.CreatedAt, &dump.DeliveredAt,
			&dump.AcknowledgedAt, &dump.FocusSummary, &dump.ContentEncoding,
			&dump.ContentSize, &dump.ContentSHA256, &dump.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan session dump: %w", err)
		}
		dumps = append(dumps, dump)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session dumps: %w", err)
	}
	return dumps, nil
}

func (s *Store) getSessionDump(ctx context.Context, query string, args ...any) (task.SessionDump, bool, error) {
	var dump task.SessionDump
	var status string
	var blob []byte
	var encoding string
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&dump.ID, &dump.ProjectID, &dump.SessionID, &dump.Scope, &dump.Sequence,
		&status, &dump.CreatedAt, &dump.DeliveredAt, &dump.AcknowledgedAt,
		&dump.FocusSummary, &encoding, &blob, &dump.ContentSize,
		&dump.ContentSHA256, &dump.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return task.SessionDump{}, false, nil
	}
	if err != nil {
		return task.SessionDump{}, false, fmt.Errorf("get session dump: %w", err)
	}
	content, err := decodeSessionDump(encoding, blob)
	if err != nil {
		return task.SessionDump{}, false, fmt.Errorf("decode session dump %s: %w", dump.ID, err)
	}
	checksum := sha256.Sum256([]byte(content))
	if fmt.Sprintf("%x", checksum) != dump.ContentSHA256 {
		return task.SessionDump{}, false, fmt.Errorf("session dump %s content hash mismatch", dump.ID)
	}
	dump.Status = task.SessionDumpStatus(status)
	dump.ContentEncoding = encoding
	dump.Content = []byte(content)
	return dump, true, nil
}

// legacySessionDumpSummary is the focus summary of a dump imported from a
// legacy tw-flow session note, which carries no focus section of its own.
const legacySessionDumpSummary = "legacy session note"

// insertLegacySessionDump stores one legacy session note as the next dump of
// its session, unless the session already holds a legacy dump, so a repeated
// import adds nothing. The note keeps its free text: it has none of the fixed
// dump sections. An acknowledged note becomes a read dump; any other note is
// pending and resume delivers it.
func insertLegacySessionDump(ctx context.Context, tx *sql.Tx, projectID string, sessionID string, content string, acknowledgedAt string, createdAt string) error {
	var existing int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM session_dumps
		WHERE project_id = ? AND session_id = ? AND origin = 'legacy'
	`, projectID, sessionID).Scan(&existing); err != nil {
		return fmt.Errorf("check legacy session dump %s: %w", sessionID, err)
	}
	if existing > 0 {
		return nil
	}
	blob, size, checksum, err := encodeSessionDump(content)
	if err != nil {
		return err
	}
	var rowScope string
	err = tx.QueryRowContext(ctx, `
		SELECT scope FROM sessions WHERE project_id = ? AND session_id = ?
	`, projectID, sessionID).Scan(&rowScope)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("resolve legacy session scope %s: %w", sessionID, err)
	}
	scope := scopeLabel(focusScopeFor(sessionID, rowScope))
	status := task.SessionDumpPending
	if acknowledgedAt != "" {
		status = task.SessionDumpRead
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO session_dumps
			(id, project_id, session_id, scope, sequence, status, created_at,
			 delivered_at, acknowledged_at, focus_summary, content_encoding,
			 content_blob, content_size, content_sha256, updated_at, origin)
		VALUES (
			?, ?, ?, ?,
			(SELECT COALESCE(MAX(sequence), 0) + 1 FROM session_dumps
			 WHERE project_id = ? AND session_id = ?),
			?, ?, '', ?, ?, ?, ?, ?, ?, ?, 'legacy'
		)
	`, newUUID(), projectID, sessionID, scope,
		projectID, sessionID,
		status, createdAt, acknowledgedAt, legacySessionDumpSummary, sessionDumpEncoding,
		blob, size, checksum, createdAt); err != nil {
		return fmt.Errorf("import legacy session note %s: %w", sessionID, err)
	}
	return nil
}

func encodeSessionDump(content string) ([]byte, int64, string, error) {
	plain := []byte(content)
	checksum := sha256.Sum256(plain)
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(plain); err != nil {
		return nil, 0, "", fmt.Errorf("compress session dump: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, 0, "", fmt.Errorf("finish session dump compression: %w", err)
	}
	return compressed.Bytes(), int64(len(plain)), fmt.Sprintf("%x", checksum), nil
}

func decodeSessionDump(encoding string, blob []byte) (string, error) {
	if encoding != sessionDumpEncoding {
		return "", fmt.Errorf("unsupported session dump encoding %q", encoding)
	}
	reader, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return "", fmt.Errorf("open compressed payload: %w", err)
	}
	defer reader.Close()
	plain, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("read compressed payload: %w", err)
	}
	return string(plain), nil
}
