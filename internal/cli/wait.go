package cli

import (
	"fmt"
)

// WaitCommand postpones task readiness until a date.
type WaitCommand struct {
	appContext
}

// Execute stores a normalized wait-until date.
func (cmd *WaitCommand) Execute(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("wait requires a task UUID and date\nACTION: Run 'jczl-flow wait <uuid> <YYYY-MM-DD|today|tomorrow>'.")
	}
	waitUntil, err := normalizeDueDate(args[1])
	if err != nil {
		return err
	}
	if waitUntil == "" {
		return fmt.Errorf("wait date cannot be empty\nACTION: Provide YYYY-MM-DD, today, or tomorrow.")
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
	if err := store.SetTaskWait(cmd.appOpts.Context(), current.ID, waitUntil); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Task %s waiting until %s\n", cmd.appOpts.DisplayMode.Format(current.ID), waitUntil)
	return nil
}
