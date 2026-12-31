package cli

import (
	"fmt"
	"strings"
)

// ExecuteCommand starts a ready task.
type ExecuteCommand struct {
	appContext
}

// Execute starts one task after checking its dependency chain.
func (cmd *ExecuteCommand) Execute(args []string) error {
	taskID, err := oneTaskID("execute", args)
	if err != nil {
		return err
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	current, err := store.FindTask(cmd.appOpts.Context(), cmd.appOpts.ProjectID, taskID)
	if err != nil {
		return err
	}
	if err := store.StartTask(cmd.appOpts.Context(), current.ID); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Started task %s\n", cmd.appOpts.DisplayMode.Format(current.ID))
	return nil
}

// OutcomeCommand records the required outcome for a task.
type OutcomeCommand struct {
	appContext
}

// Execute records all remaining arguments as one outcome message.
func (cmd *OutcomeCommand) Execute(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("outcome requires a task UUID and message\nACTION: Run 'jczl-flow outcome <uuid> <message>'.")
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	current, err := store.FindTask(cmd.appOpts.Context(), cmd.appOpts.ProjectID, args[0])
	if err != nil {
		return err
	}
	if err := store.RecordOutcome(cmd.appOpts.Context(), current.ID, strings.Join(args[1:], " ")); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Recorded outcome for task %s\n", cmd.appOpts.DisplayMode.Format(current.ID))
	return nil
}

// DoneCommand completes a task after its outcome gate passes.
type DoneCommand struct {
	appContext
}

// Execute completes one task and reports newly ready tasks in its initiative.
func (cmd *DoneCommand) Execute(args []string) error {
	taskID, err := oneTaskID("done", args)
	if err != nil {
		return err
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	current, err := store.FindTask(cmd.appOpts.Context(), cmd.appOpts.ProjectID, taskID)
	if err != nil {
		return err
	}
	if err := store.CompleteTask(cmd.appOpts.Context(), current.ID); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Completed task %s\n", cmd.appOpts.DisplayMode.Format(current.ID))

	ready, err := store.ReadyTasks(cmd.appOpts.Context(), cmd.appOpts.ProjectID, current.InitiativeName)
	if err != nil {
		return fmt.Errorf("find next ready tasks: %w", err)
	}
	for _, next := range ready {
		fmt.Fprintf(cmd.appOpts.Out(), "Ready task %s: %s\n", cmd.appOpts.DisplayMode.Format(next.ID), taskTitle(next))
	}
	return nil
}

// ReopenCommand reopens a completed task.
type ReopenCommand struct {
	appContext
}

// Execute reopens one completed task.
func (cmd *ReopenCommand) Execute(args []string) error {
	taskID, err := oneTaskID("reopen", args)
	if err != nil {
		return err
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	current, err := store.FindTask(cmd.appOpts.Context(), cmd.appOpts.ProjectID, taskID)
	if err != nil {
		return err
	}
	if err := store.ReopenTask(cmd.appOpts.Context(), current.ID); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Reopened task %s\n", cmd.appOpts.DisplayMode.Format(current.ID))
	return nil
}

// DiscardCommand discards a task with an audit outcome.
type DiscardCommand struct {
	appContext
}

// Execute discards one task and records the audit outcome.
func (cmd *DiscardCommand) Execute(args []string) error {
	taskID, err := oneTaskID("discard", args)
	if err != nil {
		return err
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	current, err := store.FindTask(cmd.appOpts.Context(), cmd.appOpts.ProjectID, taskID)
	if err != nil {
		return err
	}
	if err := store.DiscardTask(cmd.appOpts.Context(), current.ID); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Discarded task %s\n", cmd.appOpts.DisplayMode.Format(current.ID))
	return nil
}
