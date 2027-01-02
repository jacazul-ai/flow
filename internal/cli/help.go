package cli

import (
	"fmt"
	"io"
	"strings"
)

// HelpCommand renders agent-facing workflow guidance.
type HelpCommand struct {
	appContext
}

// NewHelpCommand creates a help command backed by the command registry.
func NewHelpCommand() *HelpCommand {
	return &HelpCommand{}
}

// Execute prints root help or the operational brief for one command.
func (cmd *HelpCommand) Execute(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("help accepts at most one command name")
	}

	command := ""
	if len(args) == 1 {
		command = args[0]
	}

	registry := NewCommandRegistry()
	if command != "" && command != "help" {
		entry, ok := registry.Find(command)
		if !ok {
			return fmt.Errorf("unknown help topic %q; use 'jacazul-flow help' to list commands", command)
		}
		writeCommandHelp(cmd.appOpts.Out(), entry)
		return nil
	}

	writeRootHelp(cmd.appOpts.Out())
	return nil
}

// PrintRootHelp renders the agent-facing root help without parser-generated output.
func PrintRootHelp(writer io.Writer) {
	writeRootHelp(writer)
}

func writeRootHelp(writer io.Writer) {
	fmt.Fprintln(writer, "jacazul-flow — local project workflow engine")
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "ROLE")
	fmt.Fprintln(writer, "  Preserve initiatives, chained tasks, dependencies, focus, and context.")
	fmt.Fprintln(writer, "  The current command operates on one project database at a time.")
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "WORKFLOW")
	fmt.Fprintln(writer, "  orient → plan → test → execute → record outcome → done → switch focus")
	fmt.Fprintln(writer, "  A task with an unfinished dependency is blocked; completion exposes the next ready task.")
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "COMMANDS")
	for _, group := range NewCommandRegistry().CommonGroups() {
		fmt.Fprintln(writer, group.Name)
		for _, entry := range group.Commands {
			summary := entry.Summary
			if len(entry.Aliases) > 0 {
				summary += fmt.Sprintf(" (aliases: %s)", strings.Join(entry.Aliases, ", "))
			}
			fmt.Fprintf(writer, "  %-12s %s\n", entry.Name, summary)
		}
		fmt.Fprintln(writer, "")
	}
	fmt.Fprintln(writer, "ALIASES")
	fmt.Fprintln(writer, "  Use 'jacazul-flow help <alias>' for compatibility command details.")
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "AGENT RULES")
	fmt.Fprintln(writer, "  Use short UUIDs by default (or --uuid-display=full), but resolve and persist full UUIDs.")
	fmt.Fprintln(writer, "  Read status before acting. Treat errors and ACTION lines as workflow guidance.")
	fmt.Fprintln(writer, "  Use 'jacazul-flow help <command>' for prerequisites, effects, examples, and next action.")
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "NEXT")
	fmt.Fprintln(writer, "  Run 'jacazul-flow status' to see the current project's pending work.")
	fmt.Fprintln(writer, "")
	writeGlobalOptions(writer)
}

func helpGroupOrder() []string {
	return []string{
		groupStartAndOrganize,
		groupExamineState,
		groupWorkCurrentTask,
		groupChangeReprioritize,
		groupPreserveContext,
		groupMaintainDerived,
		groupPrepareIntegrate,
		groupMigrateLegacy,
	}
}

func writeCommandHelp(writer io.Writer, entry CommandSpec) {
	fmt.Fprintf(writer, "jacazul-flow %s — %s\n\n", entry.Name, entry.Summary)
	fmt.Fprintf(writer, "USAGE\n  %s\n\n", entry.ArgsUsage)
	fmt.Fprintf(writer, "ROLE\n  %s\n\n", entry.Description)
	writeList(writer, "PREREQUISITES", entry.Prerequisites)
	writeList(writer, "SIDE EFFECTS AND OUTPUT", entry.Effects)
	writeList(writer, "EXAMPLES", entry.Examples)
	if len(entry.Aliases) > 0 {
		writeList(writer, "ALIASES", []string{strings.Join(entry.Aliases, ", ")})
	}
	fmt.Fprintf(writer, "NEXT ACTION\n  %s\n", entry.NextAction)
}

func writeGlobalOptions(writer io.Writer) {
	fmt.Fprintln(writer, "GLOBAL OPTIONS")
	fmt.Fprintln(writer, "  -v, --verbose        Enable verbose mode")
	fmt.Fprintln(writer, "  -V, --version        Show version")
	fmt.Fprintln(writer, "      --project=       Project identity [$JACAZUL_PROJECT]")
	fmt.Fprintln(writer, "      --taskdata=      Legacy Taskwarrior data directory")
	fmt.Fprintln(writer, "      --task-binary=   Explicit Taskwarrior executable for migrations")
	fmt.Fprintln(writer, "      --database-path= Project SQLite database path [$JACAZUL_FLOW_DATABASE_PATH]")
	fmt.Fprintln(writer, "      --session=       Workflow session identity [$JACAZUL_SESSION]")
	fmt.Fprintln(writer, "      --home=          Runtime home directory [$JACAZUL_HOME]")
	fmt.Fprintln(writer, "      --uuid-display=  UUID display: short (default) or full [$JACAZUL_FLOW_UUID_DISPLAY]")
	fmt.Fprintln(writer, "  -h, --help           Show this help message")
}

func writeList(writer io.Writer, heading string, values []string) {
	if len(values) == 0 {
		return
	}
	fmt.Fprintf(writer, "%s\n", heading)
	for _, value := range values {
		fmt.Fprintf(writer, "  - %s\n", strings.TrimSpace(value))
	}
	fmt.Fprintln(writer)
}
