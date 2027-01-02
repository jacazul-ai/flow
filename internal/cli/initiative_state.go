package cli

import (
	"fmt"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/task"
)

// BacklogCommand hides an initiative from default dashboards.
type BacklogCommand struct {
	appContext
}

// Execute moves an initiative to backlog.
func (cmd *BacklogCommand) Execute(args []string) error {
	return setInitiativeState(cmd.appOpts, args, task.InitiativeBacklog, "backlog")
}

// ActivateCommand restores an initiative from backlog.
type ActivateCommand struct {
	appContext
}

// Execute activates an initiative.
func (cmd *ActivateCommand) Execute(args []string) error {
	return setInitiativeState(cmd.appOpts, args, task.InitiativeActive, "activate")
}

func setInitiativeState(opts *config.AppOptions, args []string, state task.InitiativeStatus, command string) error {
	if len(args) != 1 {
		return fmt.Errorf("%s requires one initiative name\nACTION: Run 'jacazul-flow help %s'.", command, command)
	}
	store, err := openStore(opts)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.SetInitiativeStatus(opts.Context(), opts.ProjectID, args[0], state); err != nil {
		return err
	}
	if err := store.ClearCache(opts.Context(), opts.ProjectID, opts.SessionID, ""); err != nil {
		return err
	}
	fmt.Fprintf(opts.Out(), "Initiative %s: %s\n", args[0], command)
	return nil
}
