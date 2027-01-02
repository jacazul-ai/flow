package contracttest

import (
	"database/sql"
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestSessionListShowsCurrentAnchor(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	planOutput, err := runFlow(t, harness, "plan", "sessions", "First")
	if err != nil {
		t.Fatalf("create session plan: %v\n%s", err, planOutput)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(planOutput)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want one task UUID", planOutput)
	}
	if output, err := runFlow(t, harness, "focus", "ind", "task", match[1]); err != nil {
		t.Fatalf("focus session task: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "session", "list")
	if err != nil || !strings.Contains(output, "* session") || !strings.Contains(output, match[1]) {
		t.Fatalf("session list = %q, err %v; want current anchor", output, err)
	}
}

func TestSessionDumpHistoryIsAppendOnlyAndAcknowledged(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "history-session")
	output, err := runFlow(t, harness, "plan", "session-history", "Preserve dump history")
	if err != nil {
		t.Fatalf("create session history plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("session history plan output = %q, want task UUID", output)
	}
	if output, err := runFlow(t, harness, "focus", "task", match[1]); err != nil {
		t.Fatalf("focus session history task: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "dump")
	if err != nil {
		t.Fatalf("first session dump: %v\n%s", err, output)
	}
	match = regexp.MustCompile(`Session dump draft ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("first session dump = %q, want draft UUID", output)
	}
	if output, err := runFlow(t, harness, "session", "finalize", match[1], "--actions", "Run the next command"); err != nil {
		t.Fatalf("finalize first session dump: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "session", "dump"); err == nil || !strings.Contains(output, "acknowledge") {
		t.Fatalf("pending second dump = %q, err %v; want acknowledgement guard", output, err)
	}
	if output, err := runFlow(t, harness, "session", "resume"); err != nil || !strings.Contains(output, "SESSION HANDOFF") {
		t.Fatalf("resume first dump = %q, err %v", output, err)
	}
	if output, err := runFlow(t, harness, "session", "ack"); err != nil {
		t.Fatalf("ack first dump: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "dump")
	if err != nil {
		t.Fatalf("second session dump after ack: %v\n%s", err, output)
	}
	match = regexp.MustCompile(`Session dump draft ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("second session dump = %q, want draft UUID", output)
	}
	if output, err := runFlow(t, harness, "session", "finalize", match[1], "--actions", "Run the follow-up command"); err != nil {
		t.Fatalf("finalize second session dump: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "dumps")
	if err != nil {
		t.Fatalf("list session dumps: %v\n%s", err, output)
	}
	if strings.Count(output, "session-history") < 2 || !strings.Contains(output, "acknowledged") || !strings.Contains(output, "pending") {
		t.Fatalf("session dumps = %q; want two ordered statuses and focus", output)
	}
}

func TestSessionDumpHasFixedSectionsAndFinalizesAgentContent(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "fixed-sections")
	output, err := runFlow(t, harness, "plan", "session-sections", "Preserve dump sections")
	if err != nil {
		t.Fatalf("create sections plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("sections plan output = %q, want task UUID", output)
	}
	if output, err := runFlow(t, harness, "focus", "task", match[1]); err != nil {
		t.Fatalf("focus sections task: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "dump")
	if err != nil {
		t.Fatalf("create sections dump: %v\n%s", err, output)
	}
	dumpID := regexp.MustCompile(`Session dump draft ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(dumpID) != 2 {
		t.Fatalf("sections dump = %q, want draft UUID", output)
	}
	fullID := onlyPinnedTask(t, harness, "session-sections").ID
	for _, section := range []string{"## Focus", "## References", "## Actions", "## Notes", "**Plan:** `session-sections`", "**Task:** `" + fullID + "` Preserve dump sections", "jacazul-flow focus task " + fullID} {
		if !strings.Contains(output, section) {
			t.Fatalf("sections dump = %q, want %q", output, section)
		}
	}
	if output, err := runFlow(t, harness, "session", "finalize", dumpID[1], "--notes", "Keep the SQLite payload opaque"); err == nil || !strings.Contains(output, "Actions") {
		t.Fatalf("incomplete finalize = %q, err %v; want mandatory Actions error", output, err)
	}
	if output, err := runFlow(t, harness, "session", "finalize", dumpID[1], "--references", "Refs: #27; internal/cli/session.go:223", "--actions", "Run the next command", "--notes", "Keep the SQLite payload opaque"); err != nil {
		t.Fatalf("finalize sections dump: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "resume")
	if err != nil {
		t.Fatalf("resume sections dump: %v\n%s", err, output)
	}
	for _, section := range []string{"Refs: #27", "Run the next command", "Keep the SQLite payload opaque"} {
		if !strings.Contains(output, section) {
			t.Fatalf("resumed sections dump = %q, want %q", output, section)
		}
	}
	if strings.Index(output, "## Focus") > strings.Index(output, "## References") ||
		strings.Index(output, "## References") > strings.Index(output, "## Actions") ||
		strings.Index(output, "## Actions") > strings.Index(output, "## Notes") {
		t.Fatalf("resumed sections dump = %q, want fixed section order", output)
	}
}

func TestSessionDumpsListsCurrentSessionAndAllHistory(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "current-session")
	other := *harness
	other.SessionID = "old-session"

	for _, session := range []*testharness.Harness{harness, &other} {
		output, err := runFlow(t, session, "plan", session.SessionID+"-plan", session.SessionID+" task")
		if err != nil {
			t.Fatalf("create %s plan: %v\n%s", session.SessionID, err, output)
		}
		match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
		if len(match) != 2 {
			t.Fatalf("%s plan output = %q, want task UUID", session.SessionID, output)
		}
		if output, err := runFlow(t, session, "focus", "ind", "task", match[1]); err != nil {
			t.Fatalf("focus %s task: %v\n%s", session.SessionID, err, output)
		}
		createFinalizedSessionDump(t, session)
		if output, err := runFlow(t, session, "session", "ack"); err != nil {
			t.Fatalf("ack %s dump: %v\n%s", session.SessionID, err, output)
		}
	}

	output, err := runFlow(t, harness, "session", "dumps")
	if err != nil {
		t.Fatalf("list current session dumps: %v\n%s", err, output)
	}
	if !strings.Contains(output, "current-session-plan") || strings.Contains(output, "old-session-plan") || strings.Contains(output, "old-session") {
		t.Fatalf("current session dumps = %q; want current session only", output)
	}
	output, err = runFlow(t, harness, "session", "dumps", "--all")
	if err != nil {
		t.Fatalf("list all session dumps: %v\n%s", err, output)
	}
	for _, expected := range []string{"current-session", "old-session", "acknowledged", "current-session-plan", "old-session-plan"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("all session dumps = %q, want %q", output, expected)
		}
	}
}

func TestSessionPurgePreservesHistoryUntilHardConfirmed(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "current-session")
	other := *harness
	other.SessionID = "old-session"
	output, err := runFlow(t, &other, "plan", "old-plan", "Old task")
	if err != nil {
		t.Fatalf("create old plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("old plan output = %q, want task UUID", output)
	}
	if output, err := runFlow(t, &other, "focus", "ind", "task", match[1]); err != nil {
		t.Fatalf("focus old task: %v\n%s", err, output)
	}
	createFinalizedSessionDump(t, &other)
	if output, err := runFlow(t, &other, "session", "ack"); err != nil {
		t.Fatalf("ack old dump: %v\n%s", err, output)
	}

	db, err := sql.Open("sqlite", harness.DatabasePath)
	if err != nil {
		t.Fatalf("open purge database: %v", err)
	}
	if _, err := db.Exec("UPDATE sessions SET updated_at = ? WHERE project_id = ? AND session_id = ?", "2020-01-01T00:00:00Z", harness.ProjectID, other.SessionID); err != nil {
		db.Close()
		t.Fatalf("age old session: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close purge database: %v", err)
	}

	output, err = runFlow(t, harness, "session", "purge")
	if err != nil || !strings.Contains(output, "Marked 1 orphan session(s) purged") {
		t.Fatalf("logical purge = %q, err %v; want logical state change", output, err)
	}
	output, err = runFlow(t, harness, "session", "list")
	if err != nil {
		t.Fatalf("list after logical purge: %v\n%s", err, output)
	}
	if strings.Contains(output, "old-session") {
		t.Fatalf("session list after logical purge = %q; purged session leaked", output)
	}
	output, err = runFlow(t, harness, "session", "dumps", "--all")
	if err != nil || !strings.Contains(output, "old-session") {
		t.Fatalf("history after logical purge = %q, err %v; want preserved dump", output, err)
	}
	output, err = runFlow(t, harness, "session", "purge", "--hard")
	if err != nil || !strings.Contains(output, "Dry run") {
		t.Fatalf("hard purge dry run = %q, err %v; want confirmation gate", output, err)
	}
	output, err = runFlow(t, harness, "session", "purge", "--hard", "--confirm")
	if err != nil || !strings.Contains(output, "Hard-purged 1 session(s)") {
		t.Fatalf("hard purge = %q, err %v; want deletion", output, err)
	}
	output, err = runFlow(t, harness, "session", "dumps", "--all")
	if err != nil {
		t.Fatalf("history after hard purge: %v\n%s", err, output)
	}
	if strings.Contains(output, "old-session") {
		t.Fatalf("history after hard purge = %q; deleted session remained", output)
	}
}

func TestSessionListRendersTableAndHandoffState(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "current")

	output, err := runFlow(t, harness, "plan", "session-list-table", "Render session table")
	if err != nil {
		t.Fatalf("create session plan: %v\n%s", err, output)
	}
	taskID := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(taskID) != 2 {
		t.Fatalf("session plan output = %q, want task UUID", output)
	}
	if output, err := runFlow(t, harness, "focus", "ind", "task", taskID[1]); err != nil {
		t.Fatalf("focus session task: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "dump")
	if err != nil {
		t.Fatalf("session dump: %v\n%s", err, output)
	}
	dumpID := regexp.MustCompile(`Session dump draft ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(dumpID) != 2 {
		t.Fatalf("session dump = %q, want draft UUID", output)
	}
	if output, err := runFlow(t, harness, "session", "finalize", dumpID[1], "--actions", "Read the next task"); err != nil {
		t.Fatalf("finalize session dump: %v\n%s", err, output)
	}

	output, err = runFlow(t, harness, "session", "list")
	if err != nil {
		t.Fatalf("list sessions: %v\n%s", err, output)
	}
	if !regexp.MustCompile(`SESSION\s+SCOPE\s+PLAN\s+TASK\s+AGE\s+STATUS\s+HANDOFF`).MatchString(output) {
		t.Fatalf("session list = %q, want session table header", output)
	}
	for _, expected := range []string{
		"* current",
		"session-list-table",
		taskID[1],
		"active",
		"pending",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("session list = %q, want %q", output, expected)
		}
	}

	if output, err := runFlow(t, harness, "session", "ack"); err != nil {
		t.Fatalf("ack session handoff: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "list")
	if err != nil {
		t.Fatalf("list acknowledged session: %v\n%s", err, output)
	}
	if !strings.Contains(output, "acknowledged") {
		t.Fatalf("acknowledged session list = %q, want acknowledged handoff", output)
	}

	output, err = runFlow(t, harness, "session", "list", "--format", "json")
	if err != nil {
		t.Fatalf("structured session list: %v\n%s", err, output)
	}
	for _, expected := range []string{`"plan":"session-list-table"`, `"task":"` + taskID[1] + `"`, `"handoff":"acknowledged"`} {
		if !strings.Contains(output, expected) {
			t.Fatalf("structured session list = %q, want %q", output, expected)
		}
	}
}

func TestSessionListKeepsProjectSessionsIsolated(t *testing.T) {
	t.Parallel()

	first := testharness.NewHarness(t, "project-alpha", "alpha-session")
	second := testharness.NewHarness(t, "project-beta", "beta-session")

	firstOutput, err := runFlow(t, first, "plan", "alpha-plan", "Alpha task")
	if err != nil {
		t.Fatalf("create alpha plan: %v\n%s", err, firstOutput)
	}
	firstTask := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(firstOutput)
	if len(firstTask) != 2 {
		t.Fatalf("alpha plan output = %q, want task UUID", firstOutput)
	}
	if output, err := runFlow(t, first, "focus", "ind", "task", firstTask[1]); err != nil {
		t.Fatalf("focus alpha task: %v\n%s", err, output)
	}

	secondOutput, err := runFlow(t, second, "plan", "beta-plan", "Beta task")
	if err != nil {
		t.Fatalf("create beta plan: %v\n%s", err, secondOutput)
	}
	secondTask := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(secondOutput)
	if len(secondTask) != 2 {
		t.Fatalf("beta plan output = %q, want task UUID", secondOutput)
	}
	if output, err := runFlow(t, second, "focus", "ind", "task", secondTask[1]); err != nil {
		t.Fatalf("focus beta task: %v\n%s", err, output)
	}

	firstOutput, err = runFlow(t, first, "session", "list")
	if err != nil {
		t.Fatalf("list alpha sessions: %v\n%s", err, firstOutput)
	}
	if !strings.Contains(firstOutput, "alpha-session") || strings.Contains(firstOutput, "beta-session") {
		t.Fatalf("alpha session list crossed project boundary: %q", firstOutput)
	}
	if strings.Contains(firstOutput, "beta-plan") {
		t.Fatalf("alpha session list exposed beta plan: %q", firstOutput)
	}
}

func TestIndependentFocusAndNativeSessionLifecycle(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "sessions", "Task")
	if err != nil {
		t.Fatalf("create session plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("session plan output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "focus", "ind", "task", taskID); err != nil {
		t.Fatalf("independent focus: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "session", "list"); err != nil || !strings.Contains(output, "* session") {
		t.Fatalf("session list = %q, err %v; want current session", output, err)
	}
	output, err = runFlow(t, harness, "session", "dump")
	if err != nil {
		t.Fatalf("session dump: %v\n%s", err, output)
	}
	dumpID := regexp.MustCompile(`Session dump draft ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(dumpID) != 2 {
		t.Fatalf("session dump = %q, want draft UUID", output)
	}
	if output, err := runFlow(t, harness, "session", "finalize", dumpID[1], "--actions", "Read the next task"); err != nil {
		t.Fatalf("finalize session dump: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "session", "resume"); err != nil || !strings.Contains(output, "SESSION HANDOFF") {
		t.Fatalf("session resume = %q, err %v; want handoff", output, err)
	}
	if output, err := runFlow(t, harness, "session", "dump"); err == nil || !strings.Contains(output, "acknowledge") {
		t.Fatalf("duplicate session dump = %q, err %v; want acknowledgement guard", output, err)
	}
	if output, err := runFlow(t, harness, "session", "ack"); err != nil {
		t.Fatalf("session ack: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "session", "resume"); err != nil || !strings.Contains(strings.ToLower(output), "already acknowledged") {
		t.Fatalf("acknowledged resume = %q, err %v; want acknowledged note", output, err)
	}
	if output, err := runFlow(t, harness, "focus", "back"); err != nil || !strings.Contains(output, "Switched back to global focus") {
		t.Fatalf("focus back = %q, err %v; want global fallback", output, err)
	}
}
