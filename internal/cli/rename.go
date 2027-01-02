package cli

import (
	"fmt"
	"strings"

	"github.com/jacazul-ai/flow/internal/task"
)

// RenameCommand renames an initiative and preserves its task identity.
type RenameCommand struct {
	appContext
}

// Execute renames one initiative.
func (cmd *RenameCommand) Execute(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("rename requires old and new initiative names\nACTION: Run 'jacazul-flow rename <old-name> <new-name>'.")
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.RenameInitiative(cmd.appOpts.Context(), cmd.appOpts.ProjectID, args[0], args[1]); err != nil {
		return err
	}
	if err := store.ClearCache(cmd.appOpts.Context(), cmd.appOpts.ProjectID, cmd.appOpts.SessionID, ""); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Renamed initiative %s to %s\n", args[0], args[1])
	if warning := task.InitiativeNameWarning(strings.TrimSpace(args[1])); warning != "" {
		fmt.Fprintln(cmd.appOpts.Out(), warning)
	}
	return nil
}
