package contracttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

const helpPinPrompt = "$ jacazul-flow "

// TestHelpOutputIsPinned holds every help text and the usage error byte for
// byte, so the command table can be restructured without changing what an agent
// reads (docs/characterization-tests.md). Each section of the golden file
// starts with the command that produced it. See comparePin to
// accept an intended change.
func TestHelpOutputIsPinned(t *testing.T) {
	t.Parallel()

	content, err := os.ReadFile(filepath.Join("testdata", "help.txt"))
	if err != nil {
		t.Fatalf("read pinned help: %v", err)
	}
	harness := testharness.NewHarness(t, "project", "session")
	var got strings.Builder
	for line := range strings.Lines(string(content)) {
		command, ok := strings.CutPrefix(line, helpPinPrompt)
		if !ok {
			continue
		}
		// The usage error exits 1 on purpose; its text is what is pinned.
		output, _ := runFlow(t, harness, strings.Fields(command)...)
		got.WriteString(line + output)
	}
	comparePin(t, "help.txt", got.String())
}
