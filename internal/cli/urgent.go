package cli

import (
	"fmt"
)

// UrgentCommand raises the supported task priority input.
type UrgentCommand struct {
	appContext
}

// Execute marks a task high priority. Numeric urgency is derived and cannot
// be written as a manual override.
func (cmd *UrgentCommand) Execute(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("urgent requires a task UUID\nACTION: Run 'jczl-flow urgent <uuid>'. Urgency is derived from task state.")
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
	if err := store.SetTaskPriority(cmd.appOpts.Context(), current.ID, "H"); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Task %s marked high priority; urgency will be derived\n", cmd.appOpts.DisplayMode.Format(current.ID))
	return nil
}
