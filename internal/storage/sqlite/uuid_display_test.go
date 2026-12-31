package sqlite_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/task"
	"github.com/jacazul-ai/flow/internal/uuiddisplay"
)

// These refusals guard states no command can produce, so only the store can
// show that they follow the display mode too.
func TestStoreRefusalsFollowTheDisplayMode(t *testing.T) {
	t.Parallel()

	const (
		alphaTask = "aaaaaaaa-0000-4000-8000-000000000001"
		oddTask   = "bbbbbbbb-0000-4000-8000-000000000002"
		trashTask = "cccccccc-0000-4000-8000-000000000003"
		betaTask  = "dddddddd-0000-4000-8000-000000000004"
	)
	ctx := context.Background()
	for _, mode := range []uuiddisplay.Mode{uuiddisplay.Short, uuiddisplay.Full} {
		t.Run(string(mode), func(t *testing.T) {
			store, err := sqlite.OpenWithMigrationNotice(ctx, filepath.Join(t.TempDir(), "flow.sqlite3"), nil, mode)
			if err != nil {
				t.Fatalf("open store: %v", err)
			}
			defer store.Close()
			for _, bundle := range []task.ImportBundle{
				{
					ProjectID: "alpha",
					Initiatives: []task.ImportedInitiative{
						{ID: "ini-alpha", ProjectID: "alpha", Name: "alpha", Status: task.InitiativeActive},
						{ID: "ini-other", ProjectID: "alpha", Name: "other", Status: task.InitiativeActive},
					},
					Tasks: []task.ImportedTask{
						{ID: alphaTask, InitiativeID: "ini-alpha", Description: "Alpha", Status: task.Pending, Priority: "M"},
						{ID: oddTask, InitiativeID: "ini-alpha", Description: "Odd", Status: "paused", Priority: "M"},
						{ID: trashTask, InitiativeID: "ini-alpha", Description: "Trash", Status: task.Pending, Priority: "M", Bucket: task.BucketTrash},
					},
				},
				{
					ProjectID:   "beta",
					Initiatives: []task.ImportedInitiative{{ID: "ini-beta", ProjectID: "beta", Name: "beta", Status: task.InitiativeActive}},
					Tasks:       []task.ImportedTask{{ID: betaTask, InitiativeID: "ini-beta", Description: "Beta", Status: task.Pending, Priority: "M"}},
				},
			} {
				if _, err := store.ApplyImport(ctx, bundle); err != nil {
					t.Fatalf("seed %s: %v", bundle.ProjectID, err)
				}
			}

			_, crossProject := store.AddDependency(ctx, alphaTask, betaTask)
			for _, tc := range []struct {
				name string
				err  error
				want string
				ids  []string
			}{
				{"bucket", store.StartTask(ctx, trashTask), "bucket and cannot start", []string{trashTask}},
				{"status", store.StartTask(ctx, oddTask), "cannot start from status", []string{oddTask}},
				{"project", crossProject, "belong to different projects", []string{alphaTask, betaTask}},
				{"history", store.AppendHistoryEvent(ctx, task.HistoryEvent{
					TaskID: alphaTask, InitiativeID: "ini-other", EventType: "update", OccurredAt: "2026-01-01T00:00:00Z",
				}), "crosses initiative boundary", []string{alphaTask}},
			} {
				if tc.err == nil || !strings.Contains(tc.err.Error(), tc.want) {
					t.Errorf("%s refusal = %v, want %q", tc.name, tc.err, tc.want)
					continue
				}
				for _, id := range tc.ids {
					if full := strings.Contains(tc.err.Error(), id); full != (mode == uuiddisplay.Full) || !strings.Contains(tc.err.Error(), id[:8]) {
						t.Errorf("%s refusal in %s mode = %v", tc.name, mode, tc.err)
					}
				}
			}
		})
	}
}
