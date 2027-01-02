package contracttest

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

// setInitiativeName stores a name directly, as a project written before the
// title limit was enforced would hold it.
func setInitiativeName(t *testing.T, path string, oldName string, newName string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()
	result, err := db.Exec(`UPDATE initiatives SET name = ? WHERE name = ?`, newName, oldName)
	if err != nil {
		t.Fatalf("store initiative name: %v", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		t.Fatalf("stored initiative names = %d, err %v; want 1", changed, err)
	}
}

func assertContainsAll(t *testing.T, output string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(output, want) {
			t.Errorf("output = %q, want %q", output, want)
		}
	}
}

func TestTaskTitleLimitsGuideTheNextStep(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "titles", "Seed")
	if err != nil {
		t.Fatalf("create task: %v\n%s", err, output)
	}
	seed := createdTaskIDs(output)[0]

	// The multibyte title pins that the limit counts characters, not bytes.
	for _, tc := range []struct {
		name    string
		title   string
		warns   bool
		rejects bool
	}{
		{name: "79", title: strings.Repeat("a", 79)},
		{name: "80", title: strings.Repeat("b", 80), warns: true},
		{name: "120 multibyte", title: strings.Repeat("é", 120), warns: true},
		{name: "121", title: strings.Repeat("d", 121), rejects: true},
	} {
		for _, command := range []string{"plan", "amend"} {
			t.Run(command+" "+tc.name, func(t *testing.T) {
				args := []string{"plan", "titles", "EXECUTE|" + tc.title}
				if command == "amend" {
					args = []string{"amend", seed, "description=" + tc.title}
				}
				output, err := runFlow(t, harness, args...)
				if (err != nil) != tc.rejects {
					t.Fatalf("err = %v, want rejection %t\n%s", err, tc.rejects, output)
				}
				if got := strings.Contains(output, "WARNING:"); got != tc.warns {
					t.Fatalf("warning = %t, want %t\n%s", got, tc.warns, output)
				}
				switch {
				case tc.rejects:
					assertContainsAll(t, output, "ERROR: task title has 121 characters; the maximum is 120",
						"ACTION:", "50 to 79", "jacazul-flow note")
				case tc.warns:
					id := seed
					if command == "plan" {
						id = createdTaskIDs(output)[0]
					}
					assertContainsAll(t, output, "allowed up to 120", "ACTION:", "50 to 79",
						"jacazul-flow amend "+id+" description=", "jacazul-flow note "+id+" decision")
				case strings.Contains(output, "ACTION:"):
					t.Fatalf("quiet title printed guidance: %q", output)
				}

				status, err := runFlow(t, harness, "status", "titles", "--force")
				if err != nil {
					t.Fatalf("status: %v\n%s", err, status)
				}
				if stored := strings.Contains(status, tc.title); stored == tc.rejects {
					t.Fatalf("title stored = %t, want %t\n%s", stored, !tc.rejects, status)
				}
			})
		}
	}
}

func TestInitiativeNameLimitsGuideTheNextStep(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		length  int
		warns   bool
		rejects bool
	}{
		{name: "79", length: 79},
		{name: "80", length: 80, warns: true},
		{name: "120", length: 120, warns: true},
		{name: "121", length: 121, rejects: true},
	} {
		for _, command := range []string{"plan", "rename"} {
			t.Run(command+" "+tc.name, func(t *testing.T) {
				harness := testharness.NewHarness(t, "project", "session")
				other := *harness
				other.ProjectID = "other-project"
				for _, project := range []*testharness.Harness{harness, &other} {
					if output, err := runFlow(t, project, "plan", "old-name", "Task"); err != nil {
						t.Fatalf("create initiative: %v\n%s", err, output)
					}
				}

				newName := strings.Repeat("é", tc.length)
				args := []string{"plan", newName, "Task"}
				if command == "rename" {
					args = []string{"rename", "old-name", newName}
				}
				output, err := runFlow(t, harness, args...)
				if (err != nil) != tc.rejects {
					t.Fatalf("err = %v, want rejection %t\n%s", err, tc.rejects, output)
				}
				if got := strings.Contains(output, "WARNING:"); got != tc.warns {
					t.Fatalf("warning = %t, want %t\n%s", got, tc.warns, output)
				}
				if tc.rejects {
					assertContainsAll(t, output, "ERROR: initiative name has 121 characters; the maximum is 120")
				}
				if tc.rejects || tc.warns {
					assertContainsAll(t, output, "ACTION:", "kebab-case", "jacazul-flow goal")
				}

				plans, err := runFlow(t, harness, "plans", "--force")
				if err != nil {
					t.Fatalf("plans: %v\n%s", err, plans)
				}
				if stored := strings.Contains(plans, newName); stored == tc.rejects {
					t.Fatalf("name stored = %t, want %t\n%s", stored, !tc.rejects, plans)
				}
				keepsOld := command == "plan" || tc.rejects
				if kept := strings.Contains(plans, "old-name"); kept != keepsOld {
					t.Fatalf("old name kept = %t, want %t\n%s", kept, keepsOld, plans)
				}
				if tc.rejects {
					if output, err := runFlow(t, harness, "plan", "old-name", "More work"); err != nil {
						t.Fatalf("plan after a rejected name: %v\n%s", err, output)
					}
				}
				plans, err = runFlow(t, &other, "plans", "--force")
				if err != nil || !strings.Contains(plans, "old-name") || strings.Contains(plans, newName) {
					t.Fatalf("other project plans = %q, err %v; want them untouched", plans, err)
				}
			})
		}
	}
}

func TestOverLimitInitiativeStaysUsableAndRepairable(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "legacy", "First"); err != nil {
		t.Fatalf("create initiative: %v\n%s", err, output)
	}
	overLimit := strings.Repeat("x", 200)
	setInitiativeName(t, harness.DatabasePath, "legacy", overLimit)

	if output, err := runFlow(t, harness, "plan", overLimit, "Second"); err != nil {
		t.Fatalf("add a task to an existing over-limit initiative: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "rename", overLimit, "repaired"); err != nil {
		t.Fatalf("repair an over-limit name: %v\n%s", err, output)
	}
	status, err := runFlow(t, harness, "status", "repaired", "--force")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, status)
	}
	assertContainsAll(t, status, "First", "Second")
}
