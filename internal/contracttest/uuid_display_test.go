package contracttest

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jacazul-ai/flow"
	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/testharness"
)

func assertUUIDDisplay(t *testing.T, output string, full bool, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if len(id) != 36 {
			t.Fatalf("fixture ID is not a full UUID: %q", id)
		}
		if full {
			if !strings.Contains(output, id) || strings.Contains(strings.ReplaceAll(output, id, ""), id[:8]) {
				t.Errorf("output must show only full UUID %q: %s", id, output)
			}
		} else if !strings.Contains(output, id[:8]) || strings.Contains(output, id) {
			t.Errorf("output must show only short UUID %q: %s", id[:8], output)
		}
	}
}

func TestUUIDDisplayReportsAndCacheSwitches(t *testing.T) {
	t.Parallel()
	h := testharness.NewHarness(t, "project-uuid", "session-uuid")
	mustFlow(t, h, "plan", "display", "First task", "Second task")
	tasks := pinnedTasks(t, h, "display")
	if len(tasks) != 2 {
		t.Fatalf("want two tasks, got %v", tasks)
	}
	a, b := tasks[0].ID, tasks[1].ID
	ini := initiativeIDForTest(t, h, "display")
	mustFlow(t, h, "note", a, "DECISION", "Keep the context.")
	mustFlow(t, h, "focus", "task", a[:8])
	for _, tc := range []struct {
		args []string
		ids  []string
	}{
		{[]string{"status", "display"}, []string{a, b}},
		{[]string{"plans"}, []string{ini}},
		{[]string{"ponder"}, []string{a, b}},
		{[]string{"ponder", "--table"}, []string{a, b}},
		{[]string{"tree", "display"}, []string{a, b}},
		{[]string{"next", "display"}, []string{a}},
		{[]string{"blocked", "display"}, []string{b}},
		{[]string{"context", b}, []string{a, b}},
		{[]string{"notes", a[:8]}, []string{a}},
		{[]string{"focus"}, []string{a}},
		{[]string{"onboard"}, []string{a, b}},
		{[]string{"session", "show"}, []string{a}},
		{[]string{"session", "list"}, []string{a}},
		{[]string{"history", "task", a}, []string{a}},
		{[]string{"history", "initiative", ini}, []string{ini}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			for _, full := range []bool{false, true, false, true} {
				args := append([]string{}, tc.args...)
				if full {
					args = append([]string{"--uuid-display=full"}, args...)
				}
				code, stdout, stderr := run(t, context.Background(), flowEnv(h), args...)
				if code != 0 {
					t.Errorf("exit = %d, stderr = %q", code, stderr)
					continue
				}
				assertUUIDDisplay(t, stdout, full, tc.ids...)
				if tc.args[0] == "status" || tc.args[0] == "plans" || tc.args[0] == "ponder" {
					cached := mustFlow(t, h, args...)
					if !strings.Contains(cached, "[cached]") {
						t.Errorf("same-mode cache miss: %s", cached)
					}
				}
			}
		})
	}
}

func TestUUIDDisplayErrorsAndStateChanges(t *testing.T) {
	t.Parallel()
	h := testharness.NewHarness(t, "project-uuid", "session-uuid")
	created := mustFlow(t, h, "--uuid-display=full", "plan", "display", "First task", "Second task")
	ids := pinnedTasks(t, h, "display")
	a, b := ids[0].ID, ids[1].ID
	assertUUIDDisplay(t, created, true, a, b)
	for _, tc := range []struct {
		args   []string
		ids    []string
		action string
	}{
		{[]string{"execute", b[:8]}, []string{a, b}, "Complete dependency " + a},
		{[]string{"done", a[:8]}, []string{a}, "outcome " + a},
		{[]string{"note", a, "delete", "2000-01-01T00:00:00Z"}, []string{a}, "notes " + a},
	} {
		code, _, stderr := run(t, context.Background(), flowEnv(h), append([]string{"--uuid-display=full"}, tc.args...)...)
		if code == 0 || !strings.Contains(stderr, "ACTION:") {
			t.Fatalf("%v exit %d, error = %q", tc.args, code, stderr)
		}
		assertUUIDDisplay(t, stderr, true, tc.ids...)
		if tc.action != "" && !strings.Contains(stderr, tc.action) {
			t.Errorf("missing action reference %q: %q", tc.action, stderr)
		}
	}
	for _, tc := range []struct {
		args []string
		ids  []string
	}{
		{[]string{"focus", "task", a[:8]}, []string{a}},
		{[]string{"execute", a}, []string{a}},
		{[]string{"note", a[:8], "DECISION", "Context"}, []string{a}},
		{[]string{"outcome", a, "Done"}, []string{a}},
		{[]string{"done", a[:8]}, []string{a, b}},
		{[]string{"reopen", a}, []string{a}},
		{[]string{"urgent", b[:8]}, []string{b}},
		{[]string{"focus", "task", b}, []string{b}},
		{[]string{"focus", "pop"}, []string{a}},
	} {
		out := mustFlow(t, h, append([]string{"--uuid-display=full"}, tc.args...)...)
		assertUUIDDisplay(t, out, true, tc.ids...)
	}
	for _, flag := range []string{"--uuid-display=wide", "--uuid-display=FULL", "--uuid-display="} {
		code, _, stderr := run(t, context.Background(), flowEnv(h), flag, "status")
		if code == 0 || !strings.Contains(stderr, "short") || !strings.Contains(stderr, "full") || !strings.Contains(stderr, "ACTION:") {
			t.Errorf("invalid display %q: exit %d, error = %q", flag, code, stderr)
		}
	}
}

func TestUUIDDisplaySavedDumpAlwaysUsesFullTaskReference(t *testing.T) {
	t.Parallel()
	for _, full := range []bool{false, true} {
		h := testharness.NewHarness(t, "project-uuid", "session-uuid")
		mustFlow(t, h, "plan", "display", "First task")
		id := onlyPinnedTask(t, h, "display").ID
		mustFlow(t, h, "focus", "task", id[:8])
		mode := "--uuid-display=short"
		if full {
			mode = "--uuid-display=full"
		}
		code, output, stderr := run(t, context.Background(), flowEnv(h), mode, "session", "dump")
		if code != 0 {
			t.Errorf("dump exit %d: %q", code, stderr)
			continue
		}
		if !strings.Contains(output, "**Task:** `"+id+"`") || !strings.Contains(output, "jacazul-flow focus task "+id+"\n") {
			t.Fatalf("dump must preserve the full task UUID: %s", output)
		}
		match := regexp.MustCompile(`Session dump draft ([0-9a-f-]+) created`).FindStringSubmatch(output)
		if len(match) != 2 {
			t.Fatalf("missing dump ID: %s", output)
		}
		wantLen := 8
		if full {
			wantLen = 36
		}
		if len(match[1]) != wantLen {
			t.Errorf("dump display ID %q has length %d; want %d", match[1], len(match[1]), wantLen)
		}
		mustFlow(t, h, "session", "finalize", match[1], "--actions", "Continue task")
		resumed := mustFlow(t, h, mode, "session", "resume")
		if !strings.Contains(resumed, "jacazul-flow focus task "+id+"\n") {
			t.Fatal(resumed)
		}
		mustFlow(t, h, mode, "focus", "task", id)
		mustFlow(t, h, mode, "session", "ack")
	}
}

func TestUUIDDisplayStructuredRecordsAreUnchanged(t *testing.T) {
	t.Parallel()
	h := testharness.NewHarness(t, "project-uuid", "session-uuid")
	mustFlow(t, h, "plan", "display", "First task")
	id := onlyPinnedTask(t, h, "display").ID
	mustFlow(t, h, "focus", "task", id)
	for _, format := range []string{"json", "jsonl", "xml"} {
		for _, args := range [][]string{{"status", "--force"}, {"session", "list"}} {
			for _, mode := range []string{"short", "full"} {
				out := mustFlow(t, h, append(append([]string{"--uuid-display=" + mode}, args...), "--format", format)...)
				if !strings.Contains(out, id) || !strings.Contains(strings.ReplaceAll(out, id, ""), id[:8]) {
					t.Fatalf("%s %v %s dropped structured UUID forms: %s", format, args, mode, out)
				}
				if format == "json" && args[0] == "status" {
					var result struct {
						Records []pinnedTask `json:"records"`
					}
					if err := json.Unmarshal([]byte(out), &result); err != nil || len(result.Records) != 1 || result.Records[0].ID != id || result.Records[0].ShortID != id[:8] {
						t.Fatalf("structured task identity changed: %v %s", err, out)
					}
				}
			}
		}
	}
}

func TestUUIDDisplayRuntimeAndFlagPrecedence(t *testing.T) {
	h := testharness.NewHarness(t, "project-uuid", "session-uuid")
	mustFlow(t, h, "plan", "display", "First task")
	id := onlyPinnedTask(t, h, "display").ID
	t.Setenv("JACAZUL_FLOW_UUID_DISPLAY", "full")
	if got := flow.EnvFromOS().UUIDDisplay; got != "full" {
		t.Fatalf("EnvFromOS = %q", got)
	}
	for _, tc := range []struct {
		runtime, flag string
		full          bool
		invalid       bool
	}{
		{"", "", false, false}, {"full", "", true, false}, {"full", "short", false, false},
		{"short", "full", true, false}, {"wrong", "short", false, false}, {"wrong", "", false, true},
	} {
		env := flowEnv(h)
		env.UUIDDisplay = tc.runtime
		args := []string{"status", "--force"}
		if tc.flag != "" {
			args = append([]string{"--uuid-display=" + tc.flag}, args...)
		}
		code, out, err := run(t, context.Background(), env, args...)
		if tc.invalid {
			if code == 0 || !strings.Contains(err, "ACTION:") {
				t.Fatalf("invalid runtime: %d %q", code, err)
			}
			continue
		}
		if code != 0 {
			t.Fatalf("exit %d: %q", code, err)
		}
		assertUUIDDisplay(t, out, tc.full, id)
	}
}

func TestUUIDDisplayAdditionalMutations(t *testing.T) {
	t.Parallel()
	for _, full := range []bool{false, true} {
		h := testharness.NewHarness(t, "project-uuid", "session-uuid")
		mustFlow(t, h, "plan", "display", "One", "Two")
		ids := pinnedTasks(t, h, "display")
		a, b := ids[0].ID, ids[1].ID
		flag := "--uuid-display=short"
		if full {
			flag = "--uuid-display=full"
		}
		for _, tc := range []struct {
			args []string
			ids  []string
		}{
			{[]string{"amend", a[:8], "+hot"}, []string{a}},
			{[]string{"ticket", a, "#44"}, []string{a}},
			{[]string{"unblock", b[:8], a}, []string{b}},
			{[]string{"block", b, a[:8]}, []string{a, b}},
			{[]string{"block", b[:8], a}, []string{a, b}},
			{[]string{"wait", b, "2099-01-01"}, []string{b}},
			{[]string{"handoff", a[:8], "First is ready"}, []string{a}},
			{[]string{"discard", a}, []string{a}},
		} {
			out := mustFlow(t, h, append([]string{flag}, tc.args...)...)
			assertUUIDDisplay(t, out, full, tc.ids...)
		}
		code, _, err := run(t, context.Background(), flowEnv(h), flag, "organize", "order", "display", b, b)
		if code == 0 {
			t.Fatalf("expected duplicate task error")
		}
		assertUUIDDisplay(t, err, full, b)
	}
}

// The old report format is short-lived (at most ten minutes), so a legacy
// rendered cache value should be refreshed rather than treated as short mode.
func TestUUIDDisplayRefreshesLegacyTextCache(t *testing.T) {
	t.Parallel()
	const project, session = "project-uuid", "session-uuid"
	h := testharness.NewHarness(t, project, session)
	mustFlow(t, h, "plan", "display", "First task")
	id := onlyPinnedTask(t, h, "display").ID
	ctx := context.Background()
	store, err := sqlite.Open(ctx, h.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, mode := range []string{"short", "full"} {
		if err := store.SetCache(ctx, project, session, "status_display", "old rendered output", time.Now().UTC().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		out := mustFlow(t, h, "--uuid-display="+mode, "status", "display")
		if strings.Contains(out, "[cached]") {
			t.Fatalf("legacy cache should be refreshed in %s mode: %s", mode, out)
		}
		assertUUIDDisplay(t, out, mode == "full", id)
		cached := mustFlow(t, h, "--uuid-display="+mode, "status", "display")
		if !strings.Contains(cached, "[cached]") {
			t.Fatalf("refreshed cache not reused in %s mode: %s", mode, cached)
		}
	}
}

func TestUUIDDisplayAdditionalErrors(t *testing.T) {
	t.Parallel()
	h := testharness.NewHarness(t, "project-uuid", "session-uuid")
	mustFlow(t, h, "plan", "display", "One", "Two")
	ids := pinnedTasks(t, h, "display")
	a, b := ids[0].ID, ids[1].ID
	mustFlow(t, h, "discard", a)
	mustFlow(t, h, "focus", "task", b)
	dumpOutput := mustFlow(t, h, "--uuid-display=full", "session", "dump")
	match := regexp.MustCompile(`Session dump draft ([0-9a-f-]+) created`).FindStringSubmatch(dumpOutput)
	if len(match) != 2 || len(match[1]) != 36 {
		t.Fatalf("expected full draft UUID: %s", dumpOutput)
	}
	for _, tc := range []struct {
		args []string
		id   string
	}{
		{[]string{"execute", a[:8]}, a},
		{[]string{"handoff", a[:8], "Context"}, a},
		{[]string{"reopen", b[:8]}, b},
		{[]string{"outcome", a[:8], "Cannot edit completed outcome"}, a},
		{[]string{"done", a[:8]}, a},
		{[]string{"discard", a[:8]}, a},
		{[]string{"note", b[:8], "delete", "2000-01-01T00:00:00Z", "extra"}, b},
		{[]string{"organize", "first", "display", a[:8]}, a},
		{[]string{"session", "resume"}, match[1]},
		{[]string{"session", "ack"}, match[1]},
	} {
		for _, mode := range []string{"short", "full"} {
			args := append([]string{"--uuid-display=" + mode}, tc.args...)
			code, _, stderr := run(t, context.Background(), flowEnv(h), args...)
			if code == 0 {
				t.Errorf("%v unexpectedly succeeded", args)
				continue
			}
			assertUUIDDisplay(t, stderr, mode == "full", tc.id)
		}
	}
	mustFlow(t, h, "session", "finalize", match[1], "--actions", "Continue task")
	for _, mode := range []string{"short", "full"} {
		code, _, stderr := run(t, context.Background(), flowEnv(h), "--uuid-display="+mode, "session", "finalize", match[1][:8], "--actions", "Repeat")
		if code == 0 {
			t.Fatalf("finalizing a finalized dump unexpectedly succeeded in %s mode", mode)
		}
		assertUUIDDisplay(t, stderr, mode == "full", match[1])
	}
}

// The outputs no other case reaches: title warnings, the next task of an
// initiative, note changes, organize refusals and the dump listings.
func TestUUIDDisplayRemainingOutputs(t *testing.T) {
	t.Parallel()

	longTitle := strings.Repeat("Long title ", 8)
	for _, full := range []bool{false, true} {
		mode := "--uuid-display=short"
		if full {
			mode = "--uuid-display=full"
		}
		h := testharness.NewHarness(t, "project-uuid", "session-uuid")
		show := func(args ...string) string {
			t.Helper()
			return mustFlow(t, h, append([]string{mode}, args...)...)
		}

		created := show("plan", "display", longTitle)
		id := onlyPinnedTask(t, h, "display").ID
		planOne(t, h, "other", "Other task")
		assertUUIDDisplay(t, created, full, id)
		if !strings.Contains(created, "amend") {
			t.Fatalf("plan output = %q, want the title warning", created)
		}
		amended := show("amend", id, "description="+longTitle+"again")
		if !strings.Contains(amended, "amend") {
			t.Fatalf("amend output = %q, want the title warning", amended)
		}
		assertUUIDDisplay(t, amended, full, id)
		assertUUIDDisplay(t, show("focus", "plan", "display"), full, id)
		assertUUIDDisplay(t, show("notes", id), full, id)

		show("note", id, "decision", "Short lived")
		stamp := regexp.MustCompile(`\[([0-9TZ:.-]+)\] DECISION`).FindStringSubmatch(show("notes", id))
		if len(stamp) != 2 {
			t.Fatal("notes show no annotation timestamp")
		}
		assertUUIDDisplay(t, show("note", id, "delete", stamp[1]), full, id)

		show("execute", id)
		for _, refused := range [][]string{
			{"organize", "first", "display", id},
			{"organize", "first", "other", id},
		} {
			code, _, stderr := run(t, context.Background(), flowEnv(h), append([]string{mode}, refused...)...)
			if code == 0 {
				t.Errorf("%v succeeded for an active task", refused)
			}
			assertUUIDDisplay(t, stderr, full, id)
		}

		draft := mustFlow(t, h, "--uuid-display=full", "session", "dump")
		dump := regexp.MustCompile(`draft ([0-9a-f-]{36}) created`).FindStringSubmatch(draft)
		if len(dump) != 2 {
			t.Fatalf("dump output = %q, want a full dump ID", draft)
		}
		assertUUIDDisplay(t, show("session", "finalize", dump[1], "--actions", "Continue"), full, dump[1])
		assertUUIDDisplay(t, show("session", "dumps"), full, dump[1])
		assertUUIDDisplay(t, show("session", "dumps", "--all"), full, dump[1])
	}
}

// A bad value stops the commands that read tasks, before they change anything.
// It must not take away the help, or the setup a launcher runs first.
func TestUUIDDisplayInvalidValueStopsOnlyTaskCommands(t *testing.T) {
	t.Parallel()

	h := testharness.NewHarness(t, "project-uuid", "session-uuid")
	env := flowEnv(h)
	env.UUIDDisplay = "wide"

	if code, _, stderr := run(t, context.Background(), env, "plan", "display", "Task"); code == 0 || !strings.Contains(stderr, "ACTION:") {
		t.Fatalf("plan with a bad value = code %d, stderr %q; want an actionable refusal", code, stderr)
	}
	if _, err := os.Stat(h.DatabasePath); !os.IsNotExist(err) {
		t.Fatalf("a refused plan touched the database: %v", err)
	}

	source := h.WriteFile(t, "source.json", []byte(`[
  {"uuid": "11111111-1111-4111-8111-111111111111", "project": "parity", "description": "Imported", "status": "pending"}
]`))
	for _, args := range [][]string{
		{"help"}, {"help", "status"}, {"skill"}, {"info"}, {"init"},
		{"migrate", "taskwarrior", "--source", source, "--apply"},
		{"migrate", "taskwarrior", "--issues"},
	} {
		if code, _, stderr := run(t, context.Background(), env, args...); code != 0 {
			t.Errorf("%v = code %d, stderr %q; want it to ignore the display value", args, code, stderr)
		}
	}
	if _, err := flow.Init(context.Background(), env); err != nil {
		t.Errorf("Init = %v, want it to ignore the display value", err)
	}

	for _, args := range [][]string{{"status"}, {"next"}, {"focus"}, {"done", "11111111"}, {"session", "list"}} {
		code, _, stderr := run(t, context.Background(), env, args...)
		if code == 0 || !strings.Contains(stderr, `"wide"`) || !strings.Contains(stderr, "short and full") || !strings.Contains(stderr, "ACTION:") {
			t.Errorf("%v = code %d, stderr %q; want an error that names the valid values", args, code, stderr)
		}
	}
}
