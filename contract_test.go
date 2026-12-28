package flow_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	flow "github.com/jacazul-ai/flow"
	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/testharness"
)

// runFlow runs one command in process against the harness state and returns
// stdout and stderr interleaved, like the terminal shows them. A non-zero
// exit status is reported as an error.
func runFlow(t *testing.T, harness *testharness.Harness, args ...string) (string, error) {
	t.Helper()

	var output bytes.Buffer
	streams := flow.Streams{Stdin: strings.NewReader(""), Stdout: &output, Stderr: &output}
	if code := flow.Run(context.Background(), args, flowEnv(harness), streams); code != 0 {
		return output.String(), fmt.Errorf("jczl-flow %s: exit status %d", strings.Join(args, " "), code)
	}
	return output.String(), nil
}

// flowEnv selects the harness project, session and database for flow.Run.
func flowEnv(harness *testharness.Harness) flow.Env {
	return flow.Env{
		ProjectID:    harness.ProjectID,
		SessionID:    harness.SessionID,
		DatabasePath: harness.DatabasePath,
		Home:         filepath.Join(harness.Root, ".jacazul"),
	}
}

func TestPlanStateIsIsolatedByProject(t *testing.T) {
	first := testharness.NewHarness(t, "project-alpha", "session-alpha")
	second := testharness.NewHarness(t, "project-beta", "session-beta")

	firstOutput, err := runFlow(t, first, "plan", "alpha", "Alpha task")
	if err != nil {
		t.Fatalf("create alpha plan: %v\n%s", err, firstOutput)
	}
	if !strings.Contains(firstOutput, "Alpha task") {
		t.Fatalf("alpha output = %q, want task description", firstOutput)
	}

	secondOutput, err := runFlow(t, second, "plan", "beta", "Beta task")
	if err != nil {
		t.Fatalf("create beta plan: %v\n%s", err, secondOutput)
	}
	if !strings.Contains(secondOutput, "Beta task") || strings.Contains(secondOutput, "Alpha task") {
		t.Fatalf("beta output crossed project boundary: %q", secondOutput)
	}

	firstOutput, err = runFlow(t, first, "status")
	if err != nil {
		t.Fatalf("read alpha status: %v\n%s", err, firstOutput)
	}
	if !strings.Contains(firstOutput, "Alpha task") || strings.Contains(firstOutput, "Beta task") {
		t.Fatalf("alpha output crossed project boundary: %q", firstOutput)
	}
}

func TestInitiativeGoalPersistsAndRenders(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "parity", "Task"); err != nil {
		t.Fatalf("create initiative: %v\n%s", err, output)
	}
	goal := "Ship deterministic workflow parity"
	if output, err := runFlow(t, harness, "goal", "parity", goal); err != nil {
		t.Fatalf("set initiative goal: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "plans", "--format", "json", "--force")
	if err != nil {
		t.Fatalf("read initiative goal: %v\n%s", err, output)
	}
	var report struct {
		Records []struct {
			Name string `json:"name"`
			Goal string `json:"goal"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode plans: %v\n%s", err, output)
	}
	if len(report.Records) != 1 || report.Records[0].Name != "parity" || report.Records[0].Goal != goal {
		t.Fatalf("initiative records = %#v, want goal %q", report.Records, goal)
	}
	output, err = runFlow(t, harness, "ponder", "--force")
	if err != nil || !strings.Contains(output, goal) {
		t.Fatalf("ponder = %q, err %v; want initiative goal", output, err)
	}
}

func TestInitiativeGoalsStayProjectIsolated(t *testing.T) {
	first := testharness.NewHarness(t, "project-alpha", "session")
	second := testharness.NewHarness(t, "project-beta", "session")
	for _, harness := range []*testharness.Harness{first, second} {
		if output, err := runFlow(t, harness, "plan", "parity", "Task"); err != nil {
			t.Fatalf("create initiative: %v\n%s", err, output)
		}
	}
	if output, err := runFlow(t, first, "goal", "parity", "Alpha-only goal"); err != nil {
		t.Fatalf("set alpha goal: %v\n%s", err, output)
	}
	output, err := runFlow(t, second, "plans", "--format", "json", "--force")
	if err != nil {
		t.Fatalf("read beta plans: %v\n%s", err, output)
	}
	if strings.Contains(output, "Alpha-only goal") {
		t.Fatalf("beta observed alpha initiative goal: %q", output)
	}
}

func TestInitiativeAndTaskTitleLimits(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	tooLong := strings.Repeat("x", 121)
	output, err := runFlow(t, harness, "plan", "too-long", tooLong)
	if err == nil || !strings.Contains(output, "ACTION:") {
		t.Fatalf("over-limit title output = %q, err %v; want actionable rejection", output, err)
	}

	warningTitle := strings.Repeat("w", 80)
	output, err = runFlow(t, harness, "plan", "warning", warningTitle)
	if err != nil {
		t.Fatalf("warning title rejected: %v\n%s", err, output)
	}
	if !strings.Contains(strings.ToLower(output), "warning") {
		t.Fatalf("warning title output = %q, want warning", output)
	}
}

func TestPlanCreationReturnsShortUUID(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "parity", "A task")
	if err != nil {
		t.Fatalf("create plan: %v\n%s", err, output)
	}
	if !regexp.MustCompile(`Created task [0-9a-f]{8}`).MatchString(output) {
		t.Fatalf("plan output = %q, want short UUID", output)
	}
}

func TestNextRanksReadyTasksByDerivedUrgency(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "parity", "Plain"); err != nil {
		t.Fatalf("create plain task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "plan", "parity", "Due|tag|yesterday"); err != nil {
		t.Fatalf("create due task: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "next", "parity")
	if err != nil {
		t.Fatalf("next: %v\n%s", err, output)
	}
	dueIndex := strings.Index(output, "Due")
	plainIndex := strings.Index(output, "Plain")
	if dueIndex < 0 || plainIndex < 0 || dueIndex > plainIndex {
		t.Fatalf("next = %q, want due task before plain task", output)
	}
}

func TestUrgencyInheritsHighestDownstreamScore(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	planOutput, err := runFlow(t, harness, "plan", "chain", "Root", "Downstream|tag|yesterday")
	if err != nil {
		t.Fatalf("create chain: %v\n%s", err, planOutput)
	}

	output, err := runFlow(t, harness, "next", "chain", "--format", "json")
	if err != nil {
		t.Fatalf("next chain: %v\n%s", err, output)
	}
	var report struct {
		Records []struct {
			Urgency float64 `json:"urgency"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode next report: %v\n%s", err, output)
	}
	if len(report.Records) != 1 {
		t.Fatalf("next chain records = %d, want one ready root", len(report.Records))
	}
	if report.Records[0].Urgency <= 12.0 {
		t.Fatalf("root urgency = %.1f, want inherited downstream urgency", report.Records[0].Urgency)
	}
}

func TestOverdueIndependentTaskBeatsUnmarkedLongChain(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "chain", "Root", "Step 2", "Step 3", "Step 4"); err != nil {
		t.Fatalf("create chain: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "plan", "independent", "Overdue|tag|2020-01-01"); err != nil {
		t.Fatalf("create overdue task: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "next")
	if err != nil {
		t.Fatalf("next: %v\n%s", err, output)
	}
	overdueIndex := strings.Index(output, "Overdue")
	rootIndex := strings.Index(output, "Root")
	if overdueIndex < 0 || rootIndex < 0 || overdueIndex > rootIndex {
		t.Fatalf("next = %q, want overdue task before long chain root", output)
	}
}

func TestUrgentUsesPriorityInsteadOfWritingDerivedUrgency(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	planOutput, err := runFlow(t, harness, "plan", "parity", "Plain")
	if err != nil {
		t.Fatalf("create task: %v\n%s", err, planOutput)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(planOutput)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", planOutput)
	}
	if output, err := runFlow(t, harness, "urgent", match[1]); err != nil {
		t.Fatalf("urgent: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "next", "parity", "--format", "json")
	if err != nil {
		t.Fatalf("next urgent: %v\n%s", err, output)
	}
	var report struct {
		Records []struct {
			Priority string  `json:"priority"`
			Urgency  float64 `json:"urgency"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode urgent report: %v\n%s", err, output)
	}
	if len(report.Records) != 1 {
		t.Fatalf("urgent records = %d, want one task", len(report.Records))
	}
	if report.Records[0].Priority != "H" {
		t.Fatalf("urgent priority = %q, want H", report.Records[0].Priority)
	}
	if report.Records[0].Urgency >= 10.0 {
		t.Fatalf("urgent urgency = %.1f, want derived score instead of raw 15", report.Records[0].Urgency)
	}
}

func TestUnknownCommandReturnsActionableError(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "not-a-command")
	if err == nil {
		t.Fatalf("unknown command succeeded with output %q", output)
	}
	if !strings.Contains(strings.ToLower(output), "unknown") {
		t.Fatalf("unknown command output = %q, want actionable error", output)
	}
	if !strings.Contains(output, "ACTION:") {
		t.Fatalf("unknown command output = %q, want an ACTION prompt", output)
	}
}

func TestHelpProvidesAgentWorkflowBriefing(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	rootOutput, err := runFlow(t, harness, "help")
	if err != nil {
		t.Fatalf("root help failed: %v\n%s", err, rootOutput)
	}
	for _, section := range []string{"ROLE", "WORKFLOW", "COMMANDS", "AGENT RULES", "NEXT"} {
		if !strings.Contains(rootOutput, section) {
			t.Fatalf("root help = %q, want %q section", rootOutput, section)
		}
	}

	planOutput, err := runFlow(t, harness, "help", "plan")
	if err != nil {
		t.Fatalf("plan help failed: %v\n%s", err, planOutput)
	}
	for _, section := range []string{"PREREQUISITES", "SIDE EFFECTS AND OUTPUT", "EXAMPLES", "NEXT ACTION"} {
		if !strings.Contains(planOutput, section) {
			t.Fatalf("plan help = %q, want %q section", planOutput, section)
		}
	}
}

func TestRootHelpFlagsUseCustomRenderer(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	var explicitHelp string

	for _, args := range [][]string{{"help"}, {"--help"}} {
		output, err := runFlow(t, harness, args...)
		if err != nil {
			t.Fatalf("help %v failed: %v\n%s", args, err, output)
		}
		for _, section := range []string{"ROLE", "WORKFLOW", "COMMANDS", "GLOBAL OPTIONS"} {
			if !strings.Contains(output, section) {
				t.Fatalf("help %v = %q, want %q section", args, output, section)
			}
		}
		if strings.Contains(output, "Parser options:") || strings.Contains(output, "Available commands:") {
			t.Fatalf("help %v leaked go-flags output: %q", args, output)
		}
		if args[0] == "help" {
			explicitHelp = output
			continue
		}
		if output != explicitHelp {
			t.Fatalf("root help differs between help and --help\nhelp:\n%s\n--help:\n%s", explicitHelp, output)
		}
	}
}

func TestTaskLifecycleEnforcesOutcomeAndUnblocks(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	planOutput, err := runFlow(t, harness, "plan", "parity", "First", "Second")
	if err != nil {
		t.Fatalf("create plan: %v\n%s", err, planOutput)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(planOutput, -1)
	if len(matches) != 2 {
		t.Fatalf("plan output = %q, want two task UUIDs", planOutput)
	}
	first, second := matches[0][1], matches[1][1]

	if output, err := runFlow(t, harness, "execute", first); err != nil {
		t.Fatalf("execute first task: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "done", first)
	if err == nil || !strings.Contains(output, "OUTCOME") {
		t.Fatalf("done without outcome = %q, err %v; want OUTCOME gate", output, err)
	}
	if output, err := runFlow(t, harness, "outcome", first, "First is complete"); err != nil {
		t.Fatalf("record first outcome: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "done", first)
	if err != nil || !strings.Contains(output, "Ready task "+second) {
		t.Fatalf("complete first task = %q, err %v; want second ready", output, err)
	}
	if output, err := runFlow(t, harness, "execute", second); err != nil {
		t.Fatalf("execute second task: %v\n%s", err, output)
	}
}

func TestFocusSwitchesTaskStack(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	planOutput, err := runFlow(t, harness, "plan", "focus", "First", "Second")
	if err != nil {
		t.Fatalf("create focus plan: %v\n%s", err, planOutput)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(planOutput, -1)
	if len(matches) != 2 {
		t.Fatalf("plan output = %q, want two task UUIDs", planOutput)
	}
	first, second := matches[0][1], matches[1][1]

	for _, taskID := range []string{first, second} {
		if output, err := runFlow(t, harness, "focus", "task", taskID); err != nil {
			t.Fatalf("focus task %s: %v\n%s", taskID, err, output)
		}
	}
	output, err := runFlow(t, harness, "focus", "show")
	if err != nil || !strings.Contains(output, "Task: "+second) {
		t.Fatalf("focus show = %q, err %v; want second task", output, err)
	}
	output, err = runFlow(t, harness, "focus", "pop")
	if err != nil || !strings.Contains(output, first) {
		t.Fatalf("focus pop = %q, err %v; want first task", output, err)
	}
	if output, err := runFlow(t, harness, "focus", "clear"); err != nil {
		t.Fatalf("focus clear: %v\n%s", err, output)
	}
}

func TestSessionListShowsCurrentAnchor(t *testing.T) {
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

func TestDashboardShowsBlockedWorkAndBacklogLifecycle(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "dashboard", "First", "Second")
	if err != nil {
		t.Fatalf("create dashboard plan: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "ponder")
	if err != nil || !strings.Contains(output, "dashboard | Active: 0 | Ready: 1 | Total: 2") {
		t.Fatalf("ponder = %q, err %v; want the blocked task outside the ready count", output, err)
	}
	output, err = runFlow(t, harness, "tree", "dashboard")
	if err != nil || !strings.Contains(output, "READY") || !strings.Contains(output, "BLOCKED") {
		t.Fatalf("tree = %q, err %v; want dependency markers", output, err)
	}
	if output, err := runFlow(t, harness, "backlog", "dashboard"); err != nil {
		t.Fatalf("backlog dashboard: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "plans")
	if err != nil || strings.Contains(output, "dashboard") {
		t.Fatalf("plans after backlog = %q, err %v; want hidden initiative", output, err)
	}
	output, err = runFlow(t, harness, "plans", "--with-backlog")
	if err != nil || !strings.Contains(output, "dashboard") {
		t.Fatalf("plans with backlog = %q, err %v; want initiative", output, err)
	}
}

func TestStatusUsesPromptAsAdCacheSignal(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "cache", "First"); err != nil {
		t.Fatalf("create cache plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status"); err != nil {
		t.Fatalf("prime status cache: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "status")
	if err != nil || !strings.Contains(output, "[cached]") {
		t.Fatalf("cached status = %q, err %v; want Prompt as Ad signal", output, err)
	}
}

func TestRoadmapInitializationHasDuplicateGuard(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "roadmap", "First"); err != nil {
		t.Fatalf("create roadmap initiative: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "roadmap", "init"); err != nil {
		t.Fatalf("initialize roadmap: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "roadmap", "init")
	if err == nil || !strings.Contains(output, "already initialized") || !strings.Contains(output, "ACTION:") {
		t.Fatalf("duplicate roadmap init = %q, err %v; want actionable guard", output, err)
	}
	output, err = runFlow(t, harness, "roadmap", "show")
	if err != nil || !strings.Contains(output, "ROADMAP") || !strings.Contains(output, "roadmap") {
		t.Fatalf("roadmap show = %q, err %v; want ledger entry", output, err)
	}
}

func TestTaskWritePreservesOtherInitiativeStatusCache(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "cache-a", "Task A")
	if err != nil {
		t.Fatalf("create cache-a plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("cache-a output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "plan", "cache-b", "Task B"); err != nil {
		t.Fatalf("create cache-b plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-a"); err != nil {
		t.Fatalf("prime cache-a: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-b"); err != nil {
		t.Fatalf("prime cache-b: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", taskID, "decision", "Only A changed"); err != nil {
		t.Fatalf("annotate cache-a: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-b"); err != nil || !strings.Contains(output, "[cached]") {
		t.Fatalf("cache-b after cache-a write = %q, err %v; want cached", output, err)
	}
	if output, err := runFlow(t, harness, "status", "cache-a"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("cache-a after own write = %q, err %v; want refresh", output, err)
	}
}

func TestRoadmapShipChangesPhase(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "roadmap", "Task"); err != nil {
		t.Fatalf("create roadmap plan: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "roadmap", "init")
	if err != nil {
		t.Fatalf("initialize roadmap: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "roadmap", "add", "--phase", "next", "--description", "Ship this phase")
	if err != nil {
		t.Fatalf("add roadmap phase: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Roadmap phase added: \[next\] Ship this phase \(([^)]+)\)`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("roadmap add output = %q, want entry ID", output)
	}
	output, err = runFlow(t, harness, "roadmap", "ship", match[1])
	if err != nil || !strings.Contains(output, "Phase shipped: Ship this phase") {
		t.Fatalf("roadmap ship = %q, err %v; want shipped phase", output, err)
	}
	output, err = runFlow(t, harness, "roadmap", "show")
	if err != nil || !strings.Contains(output, "[shipped] Ship this phase") {
		t.Fatalf("roadmap after ship = %q, err %v; want shipped marker", output, err)
	}
}

func TestLifecycleAndFocusInvalidateStatusCache(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "cache-lifecycle", "Task")
	if err != nil {
		t.Fatalf("create cache-lifecycle plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil {
		t.Fatalf("prime lifecycle cache: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "execute", taskID); err != nil {
		t.Fatalf("execute cache task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("status after execute = %q, err %v; want refreshed cache", output, err)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || !strings.Contains(output, "[cached]") {
		t.Fatalf("reprimed lifecycle cache = %q, err %v; want cached status", output, err)
	}
	if output, err := runFlow(t, harness, "outcome", taskID, "Ready"); err != nil {
		t.Fatalf("record cache outcome: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("status after outcome = %q, err %v; want refreshed cache", output, err)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil {
		t.Fatalf("prime focus cache: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "focus", "task", taskID); err != nil {
		t.Fatalf("focus cache task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("status after focus = %q, err %v; want refreshed cache", output, err)
	}
}

func TestActiveBlockedAndOverdueViews(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "views", "Active", "Blocked", "Overdue|testing|2000-01-01")
	if err != nil {
		t.Fatalf("create views plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 3 {
		t.Fatalf("views plan output = %q, want three task UUIDs", output)
	}
	if output, err := runFlow(t, harness, "execute", matches[0][1]); err != nil {
		t.Fatalf("execute active task: %v\n%s", err, output)
	}

	output, err = runFlow(t, harness, "active")
	if err != nil || !strings.Contains(output, "Active") || strings.Contains(output, "Blocked") {
		t.Fatalf("active view = %q, err %v; want only active task", output, err)
	}
	output, err = runFlow(t, harness, "blocked")
	if err != nil || !strings.Contains(output, "Blocked") || !strings.Contains(output, "Overdue") {
		t.Fatalf("blocked view = %q, err %v; want blocked tasks", output, err)
	}
	output, err = runFlow(t, harness, "overdue")
	if err != nil || !strings.Contains(output, "Overdue") || strings.Contains(output, "Blocked") {
		t.Fatalf("overdue view = %q, err %v; want only overdue task", output, err)
	}
}

func TestHandoffExecutesAndAnnotates(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "handoff", "First", "Second")
	if err != nil {
		t.Fatalf("create handoff plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 2 {
		t.Fatalf("handoff plan output = %q, want two task UUIDs", output)
	}
	first, second := matches[0][1], matches[1][1]
	for _, args := range [][]string{
		{"execute", first},
		{"outcome", first, "First complete"},
		{"done", first},
	} {
		if output, err := runFlow(t, harness, args...); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, output)
		}
	}
	if output, err := runFlow(t, harness, "handoff", second, "Start second"); err != nil {
		t.Fatalf("handoff second task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "notes", second); err != nil || !strings.Contains(output, "HANDOFF: Start second") {
		t.Fatalf("handoff notes = %q, err %v; want HANDOFF annotation", output, err)
	}
	if output, err := runFlow(t, harness, "tree", "handoff"); err != nil || !strings.Contains(output, "[ACTIVE] "+second) {
		t.Fatalf("handoff tree = %q, err %v; want active target", output, err)
	}
}

func TestSchemaUpgradeAnnouncementCoversFreshOlderAndNewerDatabases(t *testing.T) {
	fresh := testharness.NewHarness(t, "project", "fresh-schema")
	var freshStdout, freshStderr bytes.Buffer
	if code := flow.Run(context.Background(), []string{"status"}, flowEnv(fresh), flow.Streams{Stdout: &freshStdout, Stderr: &freshStderr}); code != 0 {
		t.Fatalf("fresh schema status = %d\nstdout=%s\nstderr=%s", code, freshStdout.String(), freshStderr.String())
	}
	if strings.Contains(freshStderr.String(), "Schema upgrade required") {
		t.Fatalf("fresh schema announced an upgrade: %q", freshStderr.String())
	}

	older := testharness.NewHarness(t, "project", "older-schema")
	downgradeSchemaForTest(t, older.DatabasePath)
	var olderStdout, olderStderr bytes.Buffer
	if code := flow.Run(context.Background(), []string{"status"}, flowEnv(older), flow.Streams{Stdout: &olderStdout, Stderr: &olderStderr}); code != 0 {
		t.Fatalf("older schema status = %d\nstdout=%s\nstderr=%s", code, olderStdout.String(), olderStderr.String())
	}
	if !strings.Contains(olderStderr.String(), "Schema upgrade required: v14 -> v17") {
		t.Fatalf("older schema stderr = %q, want upgrade notice", olderStderr.String())
	}

	newer := testharness.NewHarness(t, "project", "newer-schema")
	setSchemaVersionForTest(t, newer.DatabasePath, 99)
	var newerStdout, newerStderr bytes.Buffer
	if code := flow.Run(context.Background(), []string{"status"}, flowEnv(newer), flow.Streams{Stdout: &newerStdout, Stderr: &newerStderr}); code == 0 || !strings.Contains(newerStderr.String(), "newer than") {
		t.Fatalf("newer schema status = %d\nstdout=%s\nstderr=%s", code, newerStdout.String(), newerStderr.String())
	}
}

func downgradeSchemaForTest(t *testing.T, path string) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("create schema database: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close schema database: %v", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open schema database: %v", err)
	}
	defer db.Close()
	for _, statement := range []string{
		"DROP INDEX session_dumps_lookup_idx",
		"ALTER TABLE session_dumps DROP COLUMN scope",
		"ALTER TABLE sessions DROP COLUMN scope",
		"DELETE FROM goose_db_version WHERE version_id = 17",
		"DROP TABLE migration_origins",
		"DELETE FROM goose_db_version WHERE version_id = 16",
		"DROP TABLE session_dumps",
		"ALTER TABLE sessions DROP COLUMN purged_at",
		"ALTER TABLE sessions DROP COLUMN state",
		"DELETE FROM goose_db_version WHERE version_id = 15",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("downgrade schema with %q: %v", statement, err)
		}
	}
}

func setSchemaVersionForTest(t *testing.T, path string, version int) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("create schema database: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close schema database: %v", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open schema database: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO goose_db_version (version_id, is_applied, tstamp) VALUES (?, 1, CURRENT_TIMESTAMP)", version); err != nil {
		t.Fatalf("set schema version: %v", err)
	}
}

func TestSessionDumpHistoryIsAppendOnlyAndAcknowledged(t *testing.T) {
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
	for _, section := range []string{"## Focus", "## References", "## Actions", "## Notes", "**Plan:** `session-sections`", "**Task:** `" + match[1] + "` Preserve dump sections", "jczl-flow focus task " + match[1]} {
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

func TestExternalTicketInheritanceContracts(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "ticket", "Root", "Child")
	if err != nil {
		t.Fatalf("create ticket plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 2 {
		t.Fatalf("ticket plan output = %q, want two task UUIDs", output)
	}
	root, child := matches[0][1], matches[1][1]

	if output, err := runFlow(t, harness, "ticket", root, "#PARENT-123"); err != nil {
		t.Fatalf("set parent ticket: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "focus", "task", child); err != nil {
		t.Fatalf("focus child task: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "status", "ticket")
	for _, expected := range []string{
		"[#PARENT-123] Root",
		"[#PARENT-123] Child",
		"Inherited ticket detected (#PARENT-123)",
	} {
		if err != nil || !strings.Contains(output, expected) {
			t.Fatalf("inherited ticket status = %q, err %v; want %q", output, err, expected)
		}
	}
	if output, err := runFlow(t, harness, "commit"); err != nil || !strings.Contains(output, "Refs: #PARENT-123") {
		t.Fatalf("inherited ticket commit = %q, err %v; want parent reference", output, err)
	}

	if output, err := runFlow(t, harness, "ticket", child, "#CHILD-456"); err != nil {
		t.Fatalf("set child ticket: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "status", "ticket", "--force")
	if err != nil || !strings.Contains(output, "[#CHILD-456] Child") {
		t.Fatalf("direct ticket status = %q, err %v; want child ticket", output, err)
	}
}

func TestNoteAndContextContracts(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "context", "Root", "Middle", "Leaf")
	if err != nil {
		t.Fatalf("create context plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 3 {
		t.Fatalf("context plan output = %q, want three task UUIDs", output)
	}
	root, middle, leaf := matches[0][1], matches[1][1], matches[2][1]

	if output, err := runFlow(t, harness, "note", root, "decision", "Root decision"); err != nil {
		t.Fatalf("add decision note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", middle, "research", "Middle research"); err != nil {
		t.Fatalf("add research note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", root, "question", "Why root?"); err != nil {
		t.Fatalf("add question note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", root, "hypothesis", "Root may explain it"); err != nil {
		t.Fatalf("add hypothesis note: %v\n%s", err, output)
	}

	notes, err := runFlow(t, harness, "notes", root)
	if err != nil || !strings.Contains(notes, "DECISION: Root decision") {
		t.Fatalf("notes output = %q, err %v; want decision annotation", notes, err)
	}
	timestampMatch := regexp.MustCompile(`\[([^]]+)\] DECISION: Root decision`).FindStringSubmatch(notes)
	if len(timestampMatch) != 2 {
		t.Fatalf("notes output = %q, want timestamped decision", notes)
	}

	contextOutput, err := runFlow(t, harness, "context", leaf)
	if err != nil || !strings.Contains(contextOutput, "Root") {
		t.Fatalf("context output = %q, err %v; want target context", contextOutput, err)
	}
	if output, err := runFlow(t, harness, "focus", "task", leaf); err != nil {
		t.Fatalf("focus leaf task: %v\n%s", err, output)
	}
	statusOutput, err := runFlow(t, harness, "status", "context")
	for _, expected := range []string{
		"INHERITED CONTEXT",
		"DECISION: Root decision",
		"RESEARCH: Middle research",
		"QUESTION: Why root?",
		"HYPOTHESIS: Root may explain it",
	} {
		if err != nil || !strings.Contains(statusOutput, expected) {
			t.Fatalf("status output = %q, err %v; want %q", statusOutput, err, expected)
		}
	}

	if output, err := runFlow(t, harness, "note", root, "delete", timestampMatch[1]); err != nil {
		t.Fatalf("delete annotation: %v\n%s", err, output)
	}
	remaining, err := runFlow(t, harness, "notes", root)
	if err != nil || strings.Contains(remaining, "Root decision") {
		t.Fatalf("remaining notes = %q, err %v; deleted annotation remains", remaining, err)
	}

	if output, err := runFlow(t, harness, "note", leaf, "note", "Direct context"); err != nil {
		t.Fatalf("add direct note: %v\n%s", err, output)
	}
	contextOutput, err = runFlow(t, harness, "context", leaf)
	if err != nil || !strings.Contains(contextOutput, "NOTE: Direct context") {
		t.Fatalf("direct context output = %q, err %v; want direct note", contextOutput, err)
	}
}

func TestNotesAllowCompletedTasksAndRejectInvalidKinds(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "completed-notes", "Task")
	if err != nil {
		t.Fatalf("create completed-notes plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", output)
	}
	taskID := match[1]

	if output, err := runFlow(t, harness, "note", taskID, "invalid", "Message"); err == nil || !strings.Contains(output, "ACTION: Use one of the allowed semantic types") {
		t.Fatalf("invalid note output = %q, err %v; want actionable error", output, err)
	}
	if output, err := runFlow(t, harness, "execute", taskID); err != nil {
		t.Fatalf("execute task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "outcome", taskID, "Completed"); err != nil {
		t.Fatalf("record outcome: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "done", taskID); err != nil {
		t.Fatalf("complete task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", taskID, "note", "Post-completion note"); err != nil {
		t.Fatalf("add post-completion note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "notes", taskID); err != nil || !strings.Contains(output, "NOTE: Post-completion note") {
		t.Fatalf("completed task notes = %q, err %v; want note", output, err)
	}
	if output, err := runFlow(t, harness, "ticket", taskID, "#LATE-1"); err == nil || !strings.Contains(output, "already COMPLETED") {
		t.Fatalf("completed task ticket = %q, err %v; want lifecycle protection", output, err)
	}
}

func TestNoteInvalidatesFocusedStatusCache(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "cache-notes", "Task")
	if err != nil {
		t.Fatalf("create cache-notes plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "focus", "task", taskID); err != nil {
		t.Fatalf("focus cache task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-notes"); err != nil {
		t.Fatalf("prime status cache: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", taskID, "decision", "Cache changed"); err != nil {
		t.Fatalf("add cache note: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "status", "cache-notes")
	if err != nil || strings.Contains(output, "[cached]") || !strings.Contains(output, "DECISION: Cache changed") {
		t.Fatalf("status after note = %q, err %v; want refreshed context", output, err)
	}
}

func TestRenameInitiativeTitleLimits(t *testing.T) {
	for _, tc := range []struct {
		name        string
		length      int
		wantWarning bool
		wantError   bool
	}{
		{"short", 79, false, false},
		{"warning start", 80, true, false},
		{"maximum", 120, true, false},
		{"over maximum", 121, false, true},
		{"owner reproduction", 200, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			harness := testharness.NewHarness(t, "project", "session")
			if output, err := runFlow(t, harness, "plan", "original", "Existing task"); err != nil {
				t.Fatalf("create plan: %v\n%s", err, output)
			}
			// Use multibyte runes: the limit is Unicode characters, not bytes.
			newName := strings.Repeat("é", tc.length)
			output, err := runFlow(t, harness, "rename", "original", newName)
			if tc.wantError {
				if err == nil || !strings.Contains(output, "title exceeds 120 characters") ||
					!strings.Contains(output, "ACTION: Move additional context into description") {
					t.Fatalf("rename output = %q, err %v; want actionable rejection", output, err)
				}
				plans, planErr := runFlow(t, harness, "plans", "--format", "json", "--force")
				if planErr != nil || !strings.Contains(plans, "original") || strings.Contains(plans, newName) {
					t.Fatalf("rejected rename changed initiatives: %s, %v", plans, planErr)
				}
				if output, err := runFlow(t, harness, "plan", "original", "More work"); err != nil {
					t.Fatalf("plan after rejected rename: %v\n%s", err, output)
				}
				return
			}
			if err != nil {
				t.Fatalf("rename valid title: %v\n%s", err, output)
			}
			const warning = "WARNING: initiative title exceeds 79 characters"
			if got := strings.Contains(output, warning); got != tc.wantWarning {
				t.Fatalf("rename warning = %v, want %v; output %q", got, tc.wantWarning, output)
			}
			status, err := runFlow(t, harness, "status", newName, "--force")
			if err != nil || !strings.Contains(status, "Existing task") {
				t.Fatalf("renamed initiative lost its task: %v\n%s", err, status)
			}
		})
	}
}

func TestRenameInitiativeCanRepairExistingOverLimitName(t *testing.T) {
	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "original", "Existing task"); err != nil {
		t.Fatalf("create plan: %v\n%s", err, output)
	}

	// Simulate a database written by an earlier version of rename.
	oldName := strings.Repeat("é", 121)
	db, err := sql.Open("sqlite", harness.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("UPDATE initiatives SET name = ? WHERE project_id = ? AND name = ?", oldName, harness.ProjectID, "original")
	if closeErr := db.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}

	if output, err := runFlow(t, harness, "rename", oldName, "repaired"); err != nil {
		t.Fatalf("repair old name: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "plan", "repaired", "More work"); err != nil {
		t.Fatalf("plan after repair: %v\n%s", err, output)
	}
	status, err := runFlow(t, harness, "status", "repaired", "--force")
	if err != nil || !strings.Contains(status, "Existing task") || !strings.Contains(status, "More work") {
		t.Fatalf("repaired initiative lost its tasks: %v\n%s", err, status)
	}
}
