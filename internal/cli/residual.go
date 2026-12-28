package cli

import (
	"fmt"
	"strings"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/task"
)

// AmendCommand updates task description and ticket metadata.
type AmendCommand struct {
	TagArguments
	appOpts *config.AppOptions
}

// SetAppOptions supplies project-scoped runtime options to the command.
func (cmd *AmendCommand) SetAppOptions(opts *config.AppOptions) {
	cmd.appOpts = opts
}

// Execute applies description= and ticket= updates to one task.
func (cmd *AmendCommand) Execute(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("amend requires a task UUID and metadata\nACTION: Use description=\"...\", ticket=\"...\", +tag or -tag.")
	}
	if err := validateTagMutation(cmd.TagArguments); err != nil {
		return err
	}
	update := task.TaskMetadataUpdate{}
	for _, raw := range args[1:] {
		key, value, ok := strings.Cut(raw, "=")
		if !ok {
			continue
		}
		switch key {
		case "description":
			update.Description = &value
		case "ticket":
			update.ExternalTicket = &value
		}
	}
	if update.Description == nil && update.ExternalTicket == nil && !cmd.hasTagMutation() {
		return fmt.Errorf("no valid fields to amend\nACTION: Use description=\"...\", ticket=\"...\", +tag or -tag.")
	}

	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	var current task.Task
	if update.Description != nil || update.ExternalTicket != nil {
		current, err = store.UpdateTaskMetadata(cmd.appOpts.Context(), args[0], update)
		if err != nil {
			return err
		}
	} else {
		current, err = store.GetTask(cmd.appOpts.Context(), args[0])
		if err != nil {
			return err
		}
	}
	if cmd.hasTagMutation() {
		current, err = store.UpdateTaskTags(cmd.appOpts.Context(), current.ID, cmd.WithTags, cmd.WithoutTags)
		if err != nil {
			return err
		}
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Amended task %s metadata\n", shortID(current.ID))
	return nil
}

// RenameCommand renames an initiative and preserves its task identity.
type RenameCommand struct {
	appOpts *config.AppOptions
}

// SetAppOptions supplies project-scoped runtime options to the command.
func (cmd *RenameCommand) SetAppOptions(opts *config.AppOptions) {
	cmd.appOpts = opts
}

// Execute renames one initiative.
func (cmd *RenameCommand) Execute(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("rename requires old and new initiative names\nACTION: Run 'jczl-flow rename <old-name> <new-name>'.")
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
	if task.TitleNeedsWarning(strings.TrimSpace(args[1])) {
		fmt.Fprintf(cmd.appOpts.Out(), "WARNING: initiative title exceeds %d characters\n", task.TitleWarningLength)
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Renamed initiative %s to %s\n", args[0], args[1])
	return nil
}

// UrgentCommand raises the supported task priority input.
type UrgentCommand struct {
	appOpts *config.AppOptions
}

// SetAppOptions supplies project-scoped runtime options to the command.
func (cmd *UrgentCommand) SetAppOptions(opts *config.AppOptions) {
	cmd.appOpts = opts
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
	if err := store.SetTaskPriority(cmd.appOpts.Context(), args[0], "H"); err != nil {
		return err
	}
	current, err := store.GetTask(cmd.appOpts.Context(), args[0])
	if err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Task %s marked high priority; urgency will be derived\n", shortID(current.ID))
	return nil
}

// BlockCommand adds a dependency to a task.
type BlockCommand struct {
	appOpts *config.AppOptions
}

// SetAppOptions supplies project-scoped runtime options to the command.
func (cmd *BlockCommand) SetAppOptions(opts *config.AppOptions) {
	cmd.appOpts = opts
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
	if err := store.AddDependency(cmd.appOpts.Context(), args[0], args[1]); err != nil {
		return err
	}
	current, err := store.GetTask(cmd.appOpts.Context(), args[0])
	if err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Task %s now depends on task %s\n", shortID(current.ID), shortID(args[1]))
	return nil
}

// UnblockCommand removes a dependency from a task.
type UnblockCommand struct {
	appOpts *config.AppOptions
}

// SetAppOptions supplies project-scoped runtime options to the command.
func (cmd *UnblockCommand) SetAppOptions(opts *config.AppOptions) {
	cmd.appOpts = opts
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
	if err := store.RemoveDependency(cmd.appOpts.Context(), args[0], args[1]); err != nil {
		return err
	}
	current, err := store.GetTask(cmd.appOpts.Context(), args[0])
	if err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Removed dependency from task %s\n", shortID(current.ID))
	return nil
}

// WaitCommand postpones task readiness until a date.
type WaitCommand struct {
	appOpts *config.AppOptions
}

// SetAppOptions supplies project-scoped runtime options to the command.
func (cmd *WaitCommand) SetAppOptions(opts *config.AppOptions) {
	cmd.appOpts = opts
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
	if err := store.SetTaskWait(cmd.appOpts.Context(), args[0], waitUntil); err != nil {
		return err
	}
	current, err := store.GetTask(cmd.appOpts.Context(), args[0])
	if err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Task %s waiting until %s\n", shortID(current.ID), waitUntil)
	return nil
}
