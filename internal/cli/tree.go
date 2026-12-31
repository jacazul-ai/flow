package cli

import (
	"fmt"
	"time"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/task"
)

// TreeCommand renders dependency markers for an initiative.
type TreeCommand struct {
	appContext
	ReportFormat
	TagArguments
}

// Execute renders a compact dependency tree view.
func (cmd *TreeCommand) Execute(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("tree accepts at most one initiative name")
	}
	format, err := cmd.resolve(cmd.appOpts)
	if err != nil {
		return err
	}
	initiative := ""
	if len(args) == 1 {
		initiative = args[0]
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	allTasks, err := store.ListTasks(cmd.appOpts.Context(), cmd.appOpts.ProjectID, "")
	if err != nil {
		return err
	}
	tasks := activeBucketTasks(filterTasksByTags(tasksForInitiative(allTasks, initiative), cmd.TagFilter()))
	states := task.ByID(allTasks)
	if format != formatText {
		return reportTree(cmd.appOpts, store, format, tasks, states)
	}
	if len(tasks) == 0 {
		fmt.Fprintln(cmd.appOpts.Out(), "No tasks found.")
		return nil
	}
	for _, current := range tasks {
		tags := formatTaskTags(current.Tags)
		if tags != "" {
			tags += " "
		}
		fmt.Fprintf(cmd.appOpts.Out(), "[%s] %s %s%s\n", treeMarker(current, states), cmd.appOpts.DisplayMode.Format(current.ID), tags, taskTitle(current))
	}
	return nil
}

func treeMarker(current task.Task, states map[string]task.Task) string {
	switch {
	case current.Status == task.Completed:
		return "DONE"
	case current.Status == task.Active:
		return "ACTIVE"
	}
	return string(task.ReadinessOf(current, states, time.Now()))
}

func reportTree(opts *config.AppOptions, store *sqlite.Store, format string, tasks []task.Task, states map[string]task.Task) error {
	records := make([]record, 0, len(tasks))
	for _, current := range tasks {
		built, err := taskRecord(opts.Context(), store, current)
		if err != nil {
			return err
		}
		records = append(records, append(built, field{"marker", treeMarker(current, states)}))
	}
	return writeReport(opts, format, report{command: "tree", records: records})
}
