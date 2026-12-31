package cli

import (
	"fmt"
	"strings"
)

// TicketCommand links a task to an external ticket reference.
type TicketCommand struct {
	appContext
}

// Execute stores one direct ticket reference on a task.
func (cmd *TicketCommand) Execute(args []string) error {
	if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
		return fmt.Errorf("ticket requires a task UUID and ticket reference\nACTION: Run 'jczl-flow ticket <uuid> <ticket>'.")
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
	if err := store.SetTaskTicket(cmd.appOpts.Context(), current.ID, args[1]); err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Linked ticket %s to task %s\n", strings.TrimSpace(args[1]), cmd.appOpts.DisplayMode.Format(current.ID))
	return nil
}
