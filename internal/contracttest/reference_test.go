package contracttest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// These contracts keep a task reference inside its project and literal (#42).

// taskReferenceCommands is every command that takes a task reference.
func taskReferenceCommands(reference string, own string) [][]string {
	return [][]string{
		{"execute", reference},
		{"handoff", reference, "note"},
		{"outcome", reference, "result"},
		{"done", reference},
		{"reopen", reference},
		{"discard", reference},
		{"note", reference, "decision", "text"},
		{"note", reference, "delete", "2026-01-01T00:00:00Z"},
		{"notes", reference},
		{"context", reference},
		{"ticket", reference, "#1"},
		{"amend", reference, "description=Changed"},
		{"amend", reference, "+changed"},
		{"urgent", reference},
		{"wait", reference, "2099-01-01"},
		{"block", reference, own},
		{"block", own, reference},
		{"unblock", reference, own},
		{"unblock", own, reference},
		{"history", "task", reference},
		{"focus", "task", reference},
		{"focus", "ind", "task", reference},
		{"organize", "first", "shared", reference},
	}
}

func TestTaskReferencesStayInsideTheProject(t *testing.T) {
	t.Parallel()

	alpha, beta, alphaID, betaID := pinFixture(t, "shared")
	before := pinnedTasks(t, alpha, "shared")
	history := mustFlow(t, alpha, "history", "task", alphaID)

	// A full ID is refused like a short one: knowing it gives no access.
	for _, reference := range []string{alphaID, before[0].ID} {
		for _, args := range taskReferenceCommands(reference, betaID) {
			code, stdout, stderr := run(t, context.Background(), flowEnv(beta), args...)
			if code == 0 || !strings.Contains(stderr, "not found") || !strings.Contains(stderr, "ACTION:") {
				t.Errorf("beta %v = code %d, stdout %q, stderr %q; want an actionable not found", args, code, stdout, stderr)
			}
		}
	}
	if after := pinnedTasks(t, alpha, "shared"); !slices.Equal(after, before) {
		t.Errorf("alpha changed from beta: %+v, want %+v", after, before)
	}
	if notes := mustFlow(t, alpha, "notes", alphaID); strings.Contains(notes, "HANDOFF") || strings.Contains(notes, "DECISION") {
		t.Errorf("alpha notes = %q, want nothing from beta", notes)
	}
	if after := mustFlow(t, alpha, "history", "task", alphaID); after != history {
		t.Errorf("alpha history changed from beta:\n%s\nwant\n%s", after, history)
	}
}

func TestTaskReferencesAreLiteralPrefixes(t *testing.T) {
	t.Parallel()

	alpha, _, alphaID, _ := pinFixture(t, "shared")
	own := planOne(t, alpha, "other", "Other task")
	mustFlow(t, alpha, "discard", own)

	for _, reference := range []string{"%", "_", "%" + alphaID[1:], strings.Repeat("_", 8), alphaID[:4] + "%", " "} {
		for _, args := range taskReferenceCommands(reference, own) {
			if code, stdout, _ := run(t, context.Background(), flowEnv(alpha), args...); code == 0 {
				t.Errorf("%q = %q, want a refusal", args, stdout)
			}
		}
	}
	if got := onlyPinnedTask(t, alpha, "shared"); got.Status != "pending" {
		t.Fatalf("task after wildcard references = %+v, want untouched", got)
	}

	full := onlyPinnedTask(t, alpha, "shared").ID
	for _, reference := range []string{full, alphaID, strings.ToUpper(alphaID)} {
		if output := mustFlow(t, alpha, "notes", reference); strings.Contains(output, "not found") {
			t.Fatalf("notes %s = %q, want the task", reference, output)
		}
	}
}

func TestSamePrefixInAnotherProjectIsNotAmbiguous(t *testing.T) {
	t.Parallel()

	alpha, beta, alphaID, _ := pinFixture(t, "shared")
	titles := []string{"plan", "crowd"}
	for index := range 200 {
		titles = append(titles, fmt.Sprintf("Task %d", index))
	}
	prefix, shared := alphaID[:1], false
	for _, id := range createdTaskIDs(mustFlow(t, beta, titles...)) {
		shared = shared || strings.HasPrefix(id, prefix)
	}
	if !shared {
		t.Fatalf("no beta task starts with %q; the fixture proves nothing", prefix)
	}
	mustFlow(t, alpha, "notes", prefix)
	code, _, stderr := run(t, context.Background(), flowEnv(beta), "notes", prefix)
	if code == 0 || !strings.Contains(stderr, "ACTION:") {
		t.Fatalf("beta notes %s = code %d, stderr %q; want an actionable refusal", prefix, code, stderr)
	}
}
