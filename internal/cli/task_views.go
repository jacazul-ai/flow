package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/task"
)

// ActiveCommand lists tasks currently being executed.
type ActiveCommand struct {
	appContext
	ReportFormat
	TagArguments
}

// Execute renders active tasks for the current project or initiative.
func (cmd *ActiveCommand) Execute(args []string) error {
	return listTaskView(cmd.appOpts, cmd.ReportFormat, args, cmd.TagFilter(), "ACTIVE TASKS", "No active tasks.", func(current task.Task, _ map[string]task.Task) bool {
		return current.Status == task.Active
	})
}

// BlockedCommand lists pending tasks with unfinished dependencies.
type BlockedCommand struct {
	appContext
	ReportFormat
	TagArguments
}

// Execute renders blocked tasks for the current project or initiative.
func (cmd *BlockedCommand) Execute(args []string) error {
	return listTaskView(cmd.appOpts, cmd.ReportFormat, args, cmd.TagFilter(), "BLOCKED TASKS", "No blocked tasks.", func(current task.Task, states map[string]task.Task) bool {
		return current.Status == task.Pending && task.ReadinessOf(current, states, time.Now()) == task.ReadinessBlocked
	})
}

// OverdueCommand lists pending tasks whose due date is before today.
type OverdueCommand struct {
	appContext
	ReportFormat
	TagArguments
}

// Execute renders overdue tasks for the current project or initiative.
func (cmd *OverdueCommand) Execute(args []string) error {
	today := time.Now().UTC().Format("2006-01-02")
	return listTaskView(cmd.appOpts, cmd.ReportFormat, args, cmd.TagFilter(), "OVERDUE TASKS", "No overdue tasks.", func(current task.Task, _ map[string]task.Task) bool {
		return current.Status == task.Pending && current.DueAt != "" && current.DueAt < today
	})
}

func listTaskView(
	opts *config.AppOptions,
	reportFormat ReportFormat,
	args []string,
	tagFilter task.TagFilter,
	header string,
	emptyMessage string,
	include func(task.Task, map[string]task.Task) bool,
) error {
	if len(args) > 1 {
		return fmt.Errorf("%s accepts at most one initiative name\nACTION: Run 'jacazul-flow help %s'.", strings.ToLower(strings.TrimSuffix(header, " TASKS")), strings.ToLower(strings.TrimSuffix(header, " TASKS")))
	}
	format, err := reportFormat.resolve(opts)
	if err != nil {
		return err
	}
	initiativeName := ""
	if len(args) == 1 {
		initiativeName = args[0]
	}
	store, err := openStore(opts)
	if err != nil {
		return err
	}
	defer store.Close()

	ctx := opts.Context()
	allTasks, err := store.ListTasks(ctx, opts.ProjectID, "")
	if err != nil {
		return err
	}
	initiativeTasks := tasksForInitiative(allTasks, initiativeName)
	tasks := filterTasksByTags(initiativeTasks, tagFilter)
	resolver := newTicketResolver(allTasks)
	states := task.ByID(allTasks)

	if format != formatText {
		included := make([]task.Task, 0, len(tasks))
		for _, current := range tasks {
			if current.Bucket != task.BucketActive {
				continue
			}
			if include(current, states) {
				included = append(included, current)
			}
		}
		records, err := taskRecordsWithResolver(resolver, included)
		if err != nil {
			return err
		}
		command := strings.ToLower(strings.TrimSuffix(header, " TASKS"))
		return writeReport(opts, format, report{command: command, records: records})
	}

	var output strings.Builder
	output.WriteString(header + ":\n")
	for _, current := range tasks {
		if current.Bucket != task.BucketActive || !include(current, states) {
			continue
		}
		line, err := formatStatusTask(resolver, current, opts.DisplayMode)
		if err != nil {
			return err
		}
		output.WriteString(line)
	}
	if output.Len() == len(header)+2 {
		output.WriteString(emptyMessage + "\n")
	}
	fmt.Fprint(opts.Out(), output.String())
	return nil
}

func activeBucketTasks(tasks []task.Task) []task.Task {
	active := make([]task.Task, 0, len(tasks))
	for _, current := range tasks {
		if current.Bucket == task.BucketActive {
			active = append(active, current)
		}
	}
	return active
}
