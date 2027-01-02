package contracttest

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	flow "github.com/jacazul-ai/flow"
	"github.com/jacazul-ai/flow/internal/testharness"
)

// These tests hold the workflow contract through flow.Run. The tests of the
// public Go API itself stay beside it, at the module root.

func run(t *testing.T, ctx context.Context, env flow.Env, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := flow.Run(ctx, args, env, flow.Streams{Stdout: &stdout, Stderr: &stderr})
	return code, stdout.String(), stderr.String()
}

var shortTaskIDPattern = regexp.MustCompile(`Created task ([0-9a-f]{8})`)

// runFlow runs one command in process against the harness state and returns
// stdout and stderr interleaved, like the terminal shows them. A non-zero
// exit status is reported as an error.
func runFlow(t *testing.T, harness *testharness.Harness, args ...string) (string, error) {
	t.Helper()

	var output bytes.Buffer
	streams := flow.Streams{Stdin: strings.NewReader(""), Stdout: &output, Stderr: &output}
	if code := flow.Run(context.Background(), args, flowEnv(harness), streams); code != 0 {
		return output.String(), fmt.Errorf("jacazul-flow %s: exit status %d", strings.Join(args, " "), code)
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

func createdTaskIDs(output string) []string {
	matches := shortTaskIDPattern.FindAllStringSubmatch(output, -1)
	ids := make([]string, 0, len(matches))
	for _, match := range matches {
		ids = append(ids, match[1])
	}
	return ids
}

func shortIDForTest(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

// comparePin checks output against testdata/name byte for byte and reports the
// first line that differs. After an intended change, run the test with
// FLOW_UPDATE_PINS=1 and review the diff.
func comparePin(t *testing.T, name string, got string) {
	t.Helper()

	golden := filepath.Join("testdata", name)
	if os.Getenv("FLOW_UPDATE_PINS") != "" {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatalf("update pinned output: %v", err)
		}
		return
	}
	content, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read pinned output: %v", err)
	}
	if got == string(content) {
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(content), "\n")
	for index := range max(len(gotLines), len(wantLines)) {
		gotLine, wantLine := "<end of output>", "<end of output>"
		if index < len(gotLines) {
			gotLine = gotLines[index]
		}
		if index < len(wantLines) {
			wantLine = wantLines[index]
		}
		if gotLine != wantLine {
			t.Fatalf("output changed at %s:%d\n got: %q\nwant: %q", golden, index+1, gotLine, wantLine)
		}
	}
}
