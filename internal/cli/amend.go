package cli

import (
	"fmt"
	"strings"

	"github.com/jacazul-ai/flow/internal/task"
)

const amendAction = `ACTION: Use description="...", ticket="...", +tag or -tag.`

// AmendCommand updates task description and ticket metadata.
type AmendCommand struct {
	appContext
	TagArguments
}

// Execute applies description=, ticket= and tag updates to one task, all of
// them or nothing.
func (cmd *AmendCommand) Execute(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("amend requires a task UUID and metadata\n%s", amendAction)
	}
	if err := validateTagMutation(cmd.TagArguments); err != nil {
		return err
	}
	update, err := parseAmendment(args[1:])
	if err != nil {
		return err
	}
	update.AddTags = cmd.WithTags
	update.RemoveTags = cmd.WithoutTags
	if update.Description == nil && update.ExternalTicket == nil && !cmd.hasTagMutation() {
		return fmt.Errorf("no valid fields to amend\n%s", amendAction)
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
	current, err = store.UpdateTaskMetadata(cmd.appOpts.Context(), current.ID, update)
	if err != nil {
		return err
	}
	if err := clearTaskCaches(store, cmd.appOpts, current); err != nil {
		return err
	}
	fmt.Fprintf(cmd.appOpts.Out(), "Amended task %s metadata\n", cmd.appOpts.DisplayMode.Format(current.ID))
	if update.Description == nil {
		return nil
	}
	if warning := task.TaskTitleWarning(current.Description, cmd.appOpts.DisplayMode.Format(current.ID)); warning != "" {
		fmt.Fprintln(cmd.appOpts.Out(), warning)
	}
	return nil
}

// parseAmendment reads the field=value arguments and refuses anything else,
// so a typo never passes as a successful amend.
func parseAmendment(args []string) (task.TaskMetadataUpdate, error) {
	var update task.TaskMetadataUpdate
	for _, raw := range args {
		key, value, ok := strings.Cut(raw, "=")
		switch {
		case ok && key == "description":
			update.Description = &value
		case ok && key == "ticket":
			update.ExternalTicket = &value
		case ok:
			return task.TaskMetadataUpdate{}, fmt.Errorf("amend has no field %q; nothing was changed\n%s", key, amendAction)
		default:
			return task.TaskMetadataUpdate{}, fmt.Errorf("amend cannot read %q; nothing was changed\n%s", raw, amendAction)
		}
	}
	return update, nil
}
