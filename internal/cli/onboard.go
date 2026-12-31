package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/task"
	"github.com/jacazul-ai/flow/internal/uuiddisplay"
)

// OnboardCommand renders one deterministic agent context briefing.
type OnboardCommand struct {
	appContext
	ReportFormat
	TagArguments
}

// Execute renders handoff, focus, context, and the appropriate workflow view.
func (cmd *OnboardCommand) Execute(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("onboard accepts no arguments")
	}
	format, err := cmd.resolve(cmd.appOpts)
	if err != nil {
		return err
	}

	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()

	ctx := cmd.appOpts.Context()
	focus, err := store.LoadFocus(ctx, cmd.appOpts.ProjectID, cmd.appOpts.SessionID)
	if err != nil {
		return err
	}
	scope, err := activeHandoffScope(store, cmd.appOpts)
	if err != nil {
		return err
	}
	handoff, acknowledged, err := loadOnboardHandoff(ctx, store, cmd.appOpts, scope)
	if err != nil {
		return err
	}

	if format != formatText {
		return cmd.report(store, format, focus, handoff, acknowledged, cmd.TagFilter())
	}

	output, err := renderOnboard(ctx, store, cmd.appOpts, focus, handoff, cmd.TagFilter())
	if err != nil {
		return err
	}
	if _, err := fmt.Fprint(cmd.appOpts.Out(), output); err != nil {
		return fmt.Errorf("write onboard briefing: %w", err)
	}
	return nil
}

// loadOnboardHandoff delivers the pending dump of the session's active scope
// and returns its content, empty when nothing is pending. acknowledged reports
// that the latest dump was already read, so there is nothing to replay.
func loadOnboardHandoff(ctx context.Context, store *sqlite.Store, opts *config.AppOptions, scope string) (handoff string, acknowledged bool, err error) {
	dump, found, err := store.DeliverLatestSessionDump(ctx, opts.ProjectID, opts.SessionID, scope)
	if err != nil {
		return "", false, err
	}
	if found {
		return string(dump.Content), false, nil
	}
	latest, found, err := store.GetLatestSessionDump(ctx, opts.ProjectID, opts.SessionID, scope)
	if err != nil {
		return "", false, err
	}
	return "", found && latest.Status == task.SessionDumpRead, nil
}

// report renders the onboard briefing as one record. The handoff is delivered
// without acknowledgement, as in the text briefing.
func (cmd *OnboardCommand) report(store *sqlite.Store, format string, focus task.FocusState, handoff string, acknowledged bool, tagFilter task.TagFilter) error {
	ctx := cmd.appOpts.Context()
	focusedName, err := onboardFocusedInitiative(ctx, store, cmd.appOpts, focus)
	if err != nil {
		return err
	}
	contextRecs, err := onboardContextRecords(ctx, store, focus)
	if err != nil {
		return err
	}
	tasks, initiatives, err := onboardWorkRecords(ctx, store, cmd.appOpts, focus, focusedName, tagFilter)
	if err != nil {
		return err
	}
	if err := writeReport(cmd.appOpts, format, report{command: "onboard", records: []record{{
		{"handoff", handoff},
		{"handoff_acknowledged", acknowledged},
		{"focus_initiative", focusedName},
		{"focus_task_id", focus.FocusedTaskID},
		{"context", contextRecs},
		{"tasks", tasks},
		{"initiatives", initiatives},
	}}}); err != nil {
		return err
	}
	return nil
}

func onboardContextRecords(ctx context.Context, store *sqlite.Store, focus task.FocusState) ([]record, error) {
	if focus.FocusedTaskID == "" {
		return []record{}, nil
	}
	current, err := store.FindTask(ctx, focus.ProjectID, focus.FocusedTaskID)
	if err != nil {
		return nil, err
	}
	direct, err := store.ListAnnotations(ctx, current.ID)
	if err != nil {
		return nil, err
	}
	inherited, err := store.InheritedAnnotations(ctx, current.ID)
	if err != nil {
		return nil, err
	}
	return contextRecords(current, direct, inherited), nil
}

// onboardWorkRecords mirrors the text briefing: the focused initiative's
// status when there is a focus, the ponder initiatives otherwise.
func onboardWorkRecords(ctx context.Context, store *sqlite.Store, opts *config.AppOptions, focus task.FocusState, focusedName string, tagFilter task.TagFilter) ([]record, []record, error) {
	if focusedName != "" || focus.FocusedTaskID != "" {
		allTasks, err := store.ListTasks(ctx, opts.ProjectID, "")
		if err != nil {
			return nil, nil, err
		}
		tasks := tasksForInitiative(allTasks, focusedName)
		records, err := taskRecords(ctx, store, statusTasks(filterTasksByTags(tasks, tagFilter), false))
		return records, []record{}, err
	}
	summaries, err := store.ListInitiatives(ctx, opts.ProjectID, false, true)
	if err != nil {
		return nil, nil, err
	}
	visible, _ := visibleSummaries(summaries, focus, false)
	return []record{}, initiativeRecords(visible), nil
}

func renderOnboard(
	ctx context.Context,
	store *sqlite.Store,
	opts *config.AppOptions,
	focus task.FocusState,
	handoff string,
	tagFilter task.TagFilter,
) (string, error) {
	var output strings.Builder
	output.WriteString("🚀 ONBOARD BRIEFING\n\n")

	if handoff != "" {
		output.WriteString("📋 SESSION HANDOFF (READ FIRST)\n\n")
		output.WriteString(strings.TrimRight(handoff, "\n"))
		output.WriteString("\n\n")
	}

	focusedName, err := onboardFocusedInitiative(ctx, store, opts, focus)
	if err != nil {
		return "", err
	}
	appendSessionContext(&output, focus, focusedName, opts.DisplayMode)
	if err := appendOnboardFocusContext(ctx, store, focus, &output, opts.DisplayMode); err != nil {
		return "", err
	}

	if focusedName != "" || focus.FocusedTaskID != "" {
		allTasks, err := store.ListTasks(ctx, opts.ProjectID, "")
		if err != nil {
			return "", err
		}
		tasks := filterTasksByTags(tasksForInitiative(allTasks, focusedName), tagFilter)
		status, err := renderStatus(ctx, store, opts.ProjectID, tasks, allTasks, focusedName, focus.FocusedTaskID, false, opts.DisplayMode)
		if err != nil {
			return "", err
		}
		output.WriteString("STATUS:\n")
		output.WriteString(status)
		return output.String(), nil
	}

	summaries, tasks, err := store.ListInitiativesWithTasks(ctx, opts.ProjectID, false, true)
	if err != nil {
		return "", err
	}
	dashboard, err := renderDashboard(ctx, store, opts, summaries, tasks, focus, false, false, false)
	if err != nil {
		return "", err
	}
	output.WriteString("PONDER:\n")
	output.WriteString(dashboard)
	return output.String(), nil
}

func onboardFocusedInitiative(
	ctx context.Context,
	store *sqlite.Store,
	opts *config.AppOptions,
	focus task.FocusState,
) (string, error) {
	if focus.InitiativeID != "" {
		initiative, err := store.FindInitiativeByID(ctx, opts.ProjectID, focus.InitiativeID)
		if err != nil {
			return "", err
		}
		return initiative.Name, nil
	}
	if focus.FocusedTaskID == "" {
		return "", nil
	}
	current, err := store.FindTask(ctx, focus.ProjectID, focus.FocusedTaskID)
	if err != nil {
		return "", err
	}
	return current.InitiativeName, nil
}

func appendOnboardFocusContext(
	ctx context.Context,
	store *sqlite.Store,
	focus task.FocusState,
	output *strings.Builder,
	display uuiddisplay.Mode,
) error {
	output.WriteString("FOCUS CONTEXT:\n")
	if focus.FocusedTaskID == "" {
		output.WriteString("No focused task.\n\n")
		return nil
	}

	current, err := store.FindTask(ctx, focus.ProjectID, focus.FocusedTaskID)
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Task: %s %s\n", display.Format(current.ID), taskTitle(current))
	direct, err := store.ListAnnotations(ctx, current.ID)
	if err != nil {
		return err
	}
	inherited, err := store.InheritedAnnotations(ctx, current.ID)
	if err != nil {
		return err
	}
	writeDirectContext(output, direct)
	writeInheritedContext(output, inherited, display)
	if len(direct) == 0 && len(inherited) == 0 {
		output.WriteString("No context recorded.\n")
	}
	output.WriteString("\n")
	return nil
}
