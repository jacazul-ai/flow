package cli

import (
	"fmt"
)

// BlockCommand adds a dependency to a task.
type BlockCommand struct {
	appContext
}

// Execute makes the first task depend on the second task.
func (cmd *BlockCommand) Execute(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("block requires a task UUID and dependency UUID\nACTION: Run 'jczl-flow block <uuid> <dependency-uuid>'.")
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
	dependency, err := store.FindTask(cmd.appOpts.Context(), cmd.appOpts.ProjectID, args[1])
	if err != nil {
		return err
	}
	added, err := store.AddDependency(cmd.appOpts.Context(), current.ID, dependency.ID)
	if err != nil {
		return err
	}
	if !added {
		fmt.Fprintf(cmd.appOpts.Out(), "Task %s already depends on task %s\n", cmd.appOpts.DisplayMode.Format(current.ID), cmd.appOpts.DisplayMode.Format(dependency.ID))
		return nil
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Task %s now depends on task %s\n", cmd.appOpts.DisplayMode.Format(current.ID), cmd.appOpts.DisplayMode.Format(dependency.ID))
	return nil
}

// UnblockCommand removes a dependency from a task.
type UnblockCommand struct {
	appContext
}

// Execute removes one dependency edge.
func (cmd *UnblockCommand) Execute(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("unblock requires a task UUID and dependency UUID\nACTION: Run 'jczl-flow unblock <uuid> <dependency-uuid>'.")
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
	dependency, err := store.FindTask(cmd.appOpts.Context(), cmd.appOpts.ProjectID, args[1])
	if err != nil {
		return err
	}
	if err := store.RemoveDependency(cmd.appOpts.Context(), current.ID, dependency.ID); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Removed dependency from task %s\n", cmd.appOpts.DisplayMode.Format(current.ID))
	return nil
}
