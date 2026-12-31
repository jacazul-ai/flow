package cli

import "github.com/jacazul-ai/flow/internal/config"

// appContext holds the options of one invocation. A command embeds it to
// receive them; a group that runs its subcommands overrides SetAppOptions.
type appContext struct {
	appOpts *config.AppOptions
}

// SetAppOptions receives the resolved options before Execute runs.
func (c *appContext) SetAppOptions(opts *config.AppOptions) {
	c.appOpts = opts
}

// displayID formats a UUID for text output using the invocation's selected mode.
func (c *appContext) displayID(id string) string {
	return c.appOpts.DisplayMode.Format(id)
}
