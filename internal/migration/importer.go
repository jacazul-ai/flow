// Package migration imports legacy Taskwarrior workflow snapshots into flow.
package migration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/task"
)

// LegacyTask is the subset of Taskwarrior export data used by migration.
type LegacyTask struct {
	ID             int64                `json:"id"`
	UUID           string               `json:"uuid"`
	Project        string               `json:"project"`
	Description    string               `json:"description"`
	Status         string               `json:"status"`
	Start          string               `json:"start"`
	End            string               `json:"end"`
	Entry          string               `json:"entry"`
	Modified       string               `json:"modified"`
	Due            string               `json:"due"`
	Wait           string               `json:"wait"`
	Priority       string               `json:"priority"`
	Urgency        float64              `json:"urgency"`
	ExternalTicket string               `json:"externalid"`
	Outcome        string               `json:"outcome"`
	Depends        json.RawMessage      `json:"depends"`
	Annotations    []LegacyAnnotation   `json:"annotations"`
	Tags           []string             `json:"tags"`
	Backlog        int                  `json:"backlog"`
	History        []LegacyHistoryEvent `json:"history"`
}

// LegacyHistoryEvent is a structured source history event for one task.
type LegacyHistoryEvent struct {
	SourceEventID string `json:"source_event_id"`
	Sequence      int64  `json:"sequence"`
	EventType     string `json:"event_type"`
	Property      string `json:"property"`
	OldValue      string `json:"old_value"`
	NewValue      string `json:"new_value"`
	OccurredAt    string `json:"occurred_at"`
	Actor         string `json:"actor"`
	SessionID     string `json:"session_id"`
}

// LegacyAnnotation is one Taskwarrior annotation entry.
type LegacyAnnotation struct {
	Entry       string `json:"entry"`
	Description string `json:"description"`
}

// LoadTaskwarriorExport reads one explicit JSON export snapshot.
func LoadTaskwarriorExport(path string) ([]LegacyTask, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("source export path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read source export: %w", err)
	}
	return DecodeTaskwarriorExport(data)
}

// Importer applies validated migration bundles to a native project store.
type Importer struct {
	store *sqlite.Store
}

// NewImporter creates an importer for one native project store.
func NewImporter(store *sqlite.Store) *Importer {
	return &Importer{store: store}
}

// DryRun validates a bundle and reports, without writing, what a first apply
// would count. It does not read the target, so records that already exist
// there still show as created.
func (i *Importer) DryRun(ctx context.Context, bundle task.ImportBundle) (task.ImportResult, error) {
	if err := bundle.Validate(); err != nil {
		return task.ImportResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return task.ImportResult{}, err
	}
	tagCount := 0
	for _, imported := range bundle.Tasks {
		tagCount += len(imported.Tags)
	}
	// The store keeps one copy of an annotation the source repeats.
	annotations := make(map[task.ImportedAnnotation]struct{}, len(bundle.Annotations))
	for _, annotation := range bundle.Annotations {
		annotations[annotation] = struct{}{}
	}
	return task.ImportResult{
		Created:      len(bundle.Initiatives) + len(bundle.Tasks),
		Dependencies: len(bundle.Dependencies),
		Annotations:  len(annotations),
		Tags:         tagCount,
		History:      len(bundle.History),
		Issues:       len(bundle.Issues),
	}, nil
}

// Apply validates a bundle and writes it atomically to the native store.
func (i *Importer) Apply(ctx context.Context, bundle task.ImportBundle) (task.ImportResult, error) {
	if i == nil || i.store == nil {
		return task.ImportResult{}, errors.New("migration store is required")
	}
	return i.store.ApplyImport(ctx, bundle)
}

var modePrefix = regexp.MustCompile(`^\[([A-Z-]+)\]\s*(.*)$`)

func migrateDescription(description string, legacyMap LegacyMap) (string, task.TaskMode, string, string) {
	cleaned := strings.TrimSpace(description)
	mode := task.ModeUnspecified
	modeWarning := ""
	matches := modePrefix.FindStringSubmatch(cleaned)
	if len(matches) != 0 {
		prefix := strings.TrimSpace(matches[1])
		parsed, err := task.ParseTaskMode(prefix)
		if err == nil && parsed != task.ModeUnspecified {
			mode = parsed
			cleaned = strings.TrimSpace(matches[2])
		} else if mapped, ok := legacyMap.mode(prefix); ok {
			mode = mapped
			cleaned = strings.TrimSpace(matches[2])
			modeWarning = fmt.Sprintf("mapped legacy mode prefix [%s] to %s", prefix, mapped.String())
		} else if alias, ok := task.LegacyModeAlias(prefix); ok {
			mode = alias
			cleaned = strings.TrimSpace(matches[2])
		} else {
			return cleaned, task.ModeUnspecified, fmt.Sprintf("unknown mode prefix [%s] retained in description", prefix), ""
		}
	}
	if utf8.RuneCountInString(cleaned) <= task.TitleMaxLength {
		return cleaned, mode, modeWarning, ""
	}
	prefix := []rune(cleaned)[:50]
	title := string(prefix) + " FIXME: <truncated:50>"
	if modeWarning != "" {
		modeWarning += "; "
	}
	modeWarning += fmt.Sprintf("title exceeded %d characters; full text preserved in description", task.TitleMaxLength)
	return title, mode, modeWarning, cleaned
}

func migrateAnnotation(description string, legacyMap LegacyMap) (string, string, string) {
	kind := "NOTE"
	body := strings.TrimSpace(description)
	if prefix, remainder, ok := strings.Cut(body, ":"); ok {
		prefix = strings.TrimSpace(prefix)
		if mapped, known := legacyMap.annotation(prefix); known {
			body = fmt.Sprintf("[LEGACY:%s] %s", prefix, strings.TrimSpace(remainder))
			return mapped, body, fmt.Sprintf("mapped legacy annotation kind %q to %s", prefix, mapped)
		}
		if canonical, known := task.NormalizeAnnotationKind(prefix); known {
			kind = canonical
			body = strings.TrimSpace(remainder)
		} else if prefix != "" {
			body = fmt.Sprintf("[LEGACY:%s] %s", prefix, strings.TrimSpace(remainder))
			return kind, body, fmt.Sprintf("unknown annotation kind %q retained as NOTE", prefix)
		}
	}
	if body == "" {
		body = "(empty legacy annotation)"
	}
	return kind, body, ""
}

func sourceInitiative(project string) (string, task.Bucket) {
	project = strings.TrimSpace(project)
	if project == "" {
		return "unscoped", task.BucketActive
	}
	suffixes := []struct {
		suffix string
		bucket task.Bucket
	}{
		{suffix: ":_archive", bucket: task.BucketArchive},
		{suffix: ":_trash", bucket: task.BucketTrash},
		{suffix: ":_deleted", bucket: task.BucketTrash},
	}
	for _, entry := range suffixes {
		if strings.HasSuffix(project, entry.suffix) {
			name := strings.TrimSuffix(project, entry.suffix)
			if name == "" {
				name = "unscoped"
			}
			return name, entry.bucket
		}
	}
	return project, task.BucketActive
}

func deterministicID(projectID string, initiativeName string) string {
	digest := sha256.Sum256([]byte(projectID + "\x00" + initiativeName))
	bytes := digest[:16]
	bytes[6] = (bytes[6] & 0x0f) | 0x50
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(bytes[0:4]),
		hex.EncodeToString(bytes[4:6]),
		hex.EncodeToString(bytes[6:8]),
		hex.EncodeToString(bytes[8:10]),
		hex.EncodeToString(bytes[10:16]),
	)
}

func dependencyReferences(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("must be an array: %w", err)
	}
	refs := make([]string, 0, len(values))
	for _, value := range values {
		var text string
		if err := json.Unmarshal(value, &text); err == nil {
			if strings.TrimSpace(text) != "" {
				refs = append(refs, strings.TrimSpace(text))
			}
			continue
		}
		var number json.Number
		if err := json.Unmarshal(value, &number); err != nil {
			return nil, fmt.Errorf("invalid dependency reference %s", string(value))
		}
		refs = append(refs, number.String())
	}
	return refs, nil
}

func normalizeTimestamp(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	for _, layout := range []string{
		"20060102T150405Z",
		"20060102T150405",
		time.RFC3339Nano,
		time.RFC3339,
	} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed.UTC().Format(time.RFC3339Nano), nil
		}
	}
	return "", fmt.Errorf("invalid timestamp %q", value)
}

func normalizeDate(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if timestamp, err := normalizeTimestamp(value); err == nil {
		return timestamp[:10], nil
	}
	for _, layout := range []string{"20060102", "2006-01-02"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed.UTC().Format("2006-01-02"), nil
		}
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	switch strings.ToLower(value) {
	case "today":
		return today.Format("2006-01-02"), nil
	case "tomorrow":
		return today.AddDate(0, 0, 1).Format("2006-01-02"), nil
	case "yesterday":
		return today.AddDate(0, 0, -1).Format("2006-01-02"), nil
	default:
		return "", fmt.Errorf("invalid date %q", value)
	}
}

func migrateTags(source []string) ([]string, bool) {
	stored := make([]string, 0, len(source))
	hasDiscarded := false
	for _, raw := range source {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if strings.EqualFold(tag, "DISCARDED") {
			hasDiscarded = true
			continue
		}
		stored = append(stored, tag)
	}
	return task.NormalizeTags(stored), hasDiscarded
}

func migrationTimestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
