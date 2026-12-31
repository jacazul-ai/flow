package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/jacazul-ai/flow/internal/task"
)

// PlanCommand creates a plan and its initial tasks.
type PlanCommand struct {
	appContext
}

// Execute creates one pending task for each description after the plan name.
// Every spec is read before anything is stored, and the plan is stored whole.
func (cmd *PlanCommand) Execute(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("plan requires a name and at least one task")
	}
	specs := make([]task.CreateTaskInput, 0, len(args)-1)
	for _, raw := range args[1:] {
		description, mode, dueAt, err := parseTaskSpec(raw)
		if err != nil {
			return err
		}
		specs = append(specs, task.CreateTaskInput{Description: description, Mode: mode, DueAt: dueAt})
	}

	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()

	initiative, created, err := store.CreatePlan(cmd.appOpts.Context(), task.CreateInitiativeInput{
		ProjectID: cmd.appOpts.ProjectID,
		Name:      args[0],
	}, specs)
	if err != nil {
		return err
	}
	if warning := task.InitiativeNameWarning(initiative.Name); warning != "" {
		fmt.Fprintln(cmd.appOpts.Out(), warning)
	}
	for _, current := range created {
		fmt.Fprintf(cmd.appOpts.Out(), "Created task %s: %s\n", cmd.appOpts.DisplayMode.Format(current.ID), taskTitle(current))
		if warning := task.TaskTitleWarning(current.Description, cmd.appOpts.DisplayMode.Format(current.ID)); warning != "" {
			fmt.Fprintln(cmd.appOpts.Out(), warning)
		}
	}
	return clearTaskCaches(store, cmd.appOpts, task.Task{InitiativeName: initiative.Name})
}

// taskSpecAction guides the correction of a task spec without a title.
const taskSpecAction = "ACTION: Write each task as 'title' or 'MODE|title|tag|due'."

func parseTaskSpec(raw string) (description string, mode task.TaskMode, dueAt string, err error) {
	parts := strings.Split(raw, "|")
	if len(parts) == 1 {
		if strings.TrimSpace(parts[0]) == "" {
			return "", task.ModeUnspecified, "", fmt.Errorf("task description cannot be empty\n%s", taskSpecAction)
		}
		return strings.TrimSpace(parts[0]), task.ModeUnspecified, "", nil
	}

	if specMode, ok := interactionMode(parts[0]); ok {
		if len(parts) < 2 || strings.TrimSpace(parts[1]) == "" {
			return "", task.ModeUnspecified, "", fmt.Errorf("task description is required in %q\n%s", raw, taskSpecAction)
		}
		description = strings.TrimSpace(parts[1])
		mode = specMode
		if len(parts) >= 4 {
			dueAt = parts[3]
		}
	} else {
		description = strings.TrimSpace(parts[0])
		if len(parts) >= 3 {
			dueAt = parts[2]
		}
	}
	if description == "" {
		return "", task.ModeUnspecified, "", fmt.Errorf("task description cannot be empty\n%s", taskSpecAction)
	}
	dueAt, err = normalizeDueDate(dueAt)
	if err != nil {
		return "", task.ModeUnspecified, "", err
	}
	return description, mode, dueAt, nil
}

// interactionMode reads the mode field of a task spec: a catalog mode or a
// legacy alias such as PLAN.
func interactionMode(value string) (task.TaskMode, bool) {
	if mode, err := task.ParseTaskMode(value); err == nil && mode != task.ModeUnspecified {
		return mode, true
	}
	return task.LegacyModeAlias(value)
}

// dueDateLayout is the absolute due date form accepted in task specs.
const dueDateLayout = "2006-01-02"

// dueDateKeywords are the relative due dates accepted in task specs, as day
// offsets from today in UTC.
var dueDateKeywords = []struct {
	name string
	days int
}{
	{"yesterday", -1},
	{"today", 0},
	{"tomorrow", 1},
}

func normalizeDueDate(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for _, keyword := range dueDateKeywords {
		if strings.EqualFold(value, keyword.name) {
			return today.AddDate(0, 0, keyword.days).Format(dueDateLayout), nil
		}
	}
	parsed, err := time.Parse(dueDateLayout, value)
	if err != nil {
		forms := acceptedDueDateForms()
		return "", fmt.Errorf("invalid due date %q; use %s\nACTION: Set the due field of the task spec to one of those forms or leave it empty.", value, forms)
	}
	return parsed.Format(dueDateLayout), nil
}

// acceptedDueDateForms lists the absolute layout and every keyword, read from
// dueDateKeywords so the message never drifts from the parser.
func acceptedDueDateForms() string {
	forms := []string{"YYYY-MM-DD"}
	for _, keyword := range dueDateKeywords {
		forms = append(forms, keyword.name)
	}
	return strings.Join(forms[:len(forms)-1], ", ") + ", or " + forms[len(forms)-1]
}
