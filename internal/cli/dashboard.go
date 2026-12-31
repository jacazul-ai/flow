package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/task"
	"github.com/jacazul-ai/flow/internal/uuiddisplay"
)

// PonderCommand renders the project-wide initiative dashboard.
type PonderCommand struct {
	appContext
	ReportFormat

	All         bool `long:"all" description:"Include completed initiatives"`
	WithBacklog bool `long:"with-backlog" description:"Include backlog initiatives"`
	Table       bool `long:"table" description:"Render the tactical readout as a table"`
	Force       bool `long:"force" description:"Bypass the dashboard cache"`
}

// Execute renders initiative counts for the current project.
func (cmd *PonderCommand) Execute(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("ponder accepts at most one project filter")
	}
	format, err := cmd.resolve(cmd.appOpts)
	if err != nil {
		return err
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	if format != formatText {
		return reportPonder(store, cmd.appOpts, format, cmd.All, cmd.WithBacklog, cmd.Force)
	}
	return renderPonder(store, cmd.appOpts, cmd.All, cmd.WithBacklog, cmd.Table, cmd.Force)
}

// PlansCommand lists initiatives using the same dashboard model as ponder.
type PlansCommand struct {
	appContext
	ReportFormat

	All         bool `long:"all" description:"Include completed initiatives"`
	Closed      bool `long:"closed" description:"Show completed initiatives only"`
	WithBacklog bool `long:"with-backlog" description:"Include backlog initiatives"`
	Force       bool `long:"force" description:"Bypass the dashboard cache"`
}

// Execute lists initiative summaries.
func (cmd *PlansCommand) Execute(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("plans accepts no arguments")
	}
	format, err := cmd.resolve(cmd.appOpts)
	if err != nil {
		return err
	}
	store, err := openStore(cmd.appOpts)
	if err != nil {
		return err
	}
	defer store.Close()
	if format != formatText {
		return reportPlans(store, cmd.appOpts, format, cmd.All, cmd.Closed, cmd.WithBacklog, cmd.Force)
	}
	return renderPlans(store, cmd.appOpts, cmd.All, cmd.Closed, cmd.WithBacklog, cmd.Force)
}

// reportPlans renders the plans records. It filters exactly as the text
// list does and carries the cache fact as meta.cached.
func reportPlans(store *sqlite.Store, opts *config.AppOptions, format string, all bool, closed bool, withBacklog bool, force bool) error {
	return reportDashboard(store, opts, format, "plans", plansCacheKey(all, closed, withBacklog), force, 5*time.Minute,
		func(summaries []task.InitiativeSummary, _ task.FocusState) []task.InitiativeSummary {
			return plansSummaries(summaries, all, closed)
		}, withBacklog)
}

// reportPonder renders the initiatives the ponder dashboard shows.
func reportPonder(store *sqlite.Store, opts *config.AppOptions, format string, all bool, withBacklog bool, force bool) error {
	return reportDashboard(store, opts, format, "ponder", ponderCacheKey(all, withBacklog, false), force, 10*time.Minute,
		func(summaries []task.InitiativeSummary, focus task.FocusState) []task.InitiativeSummary {
			visible, _ := visibleSummaries(summaries, focus, all)
			return visible
		}, withBacklog)
}

func reportDashboard(
	store *sqlite.Store,
	opts *config.AppOptions,
	format string,
	command string,
	cacheKey string,
	force bool,
	ttl time.Duration,
	selectSummaries func([]task.InitiativeSummary, task.FocusState) []task.InitiativeSummary,
	withBacklog bool,
) error {
	ctx := opts.Context()
	if !force {
		cached, found, err := loadCachedReport(ctx, store, opts, cacheKey)
		if err != nil {
			return err
		}
		if found {
			cached.command = command
			return writeReport(opts, format, cached)
		}
	}
	summaries, err := store.ListInitiatives(ctx, opts.ProjectID, withBacklog, true)
	if err != nil {
		return err
	}
	focus, err := store.LoadFocus(ctx, opts.ProjectID, opts.SessionID)
	if err != nil {
		return err
	}
	records := initiativeRecords(selectSummaries(summaries, focus))
	if err := writeReport(opts, format, report{command: command, records: records}); err != nil {
		return err
	}
	return storeCachedReport(ctx, store, opts, cacheKey, records, ttl)
}

func renderPlans(store *sqlite.Store, opts *config.AppOptions, all bool, closed bool, withBacklog bool, force bool) error {
	cacheKey := plansCacheKey(all, closed, withBacklog)
	ctx := opts.Context()
	if !force {
		found, err := textReportCached(ctx, store, opts, cacheKey)
		if err != nil {
			return err
		}
		if found {
			fmt.Fprintln(opts.Out(), "🐊 [cached] Plans unchanged. Use --force to refresh.")
			return nil
		}
	}
	summaries, err := store.ListInitiatives(ctx, opts.ProjectID, withBacklog, true)
	if err != nil {
		return err
	}
	output := renderPlanList(opts.ProjectID, summaries, all, closed, opts.DisplayMode)
	fmt.Fprint(opts.Out(), output)
	return storeTextReportCache(ctx, store, opts, cacheKey, 5*time.Minute)
}

func plansCacheKey(all bool, closed bool, withBacklog bool) string {
	cacheKey := "plans"
	if all {
		cacheKey += "_all"
	}
	if closed {
		cacheKey += "_closed"
	}
	if withBacklog {
		cacheKey += "_backlog"
	}
	return cacheKey
}

// plansSummaries keeps the initiatives the plans list shows: open ones by
// default, completed ones with --closed, and both with --all.
func plansSummaries(summaries []task.InitiativeSummary, all bool, closed bool) []task.InitiativeSummary {
	shown := make([]task.InitiativeSummary, 0, len(summaries))
	for _, summary := range summaries {
		isClosed := summary.Initiative.Status == task.InitiativeCompleted
		if closed && !isClosed {
			continue
		}
		if !all && !closed && isClosed {
			continue
		}
		shown = append(shown, summary)
	}
	return shown
}

func renderPlanList(projectID string, summaries []task.InitiativeSummary, all bool, closed bool, display uuiddisplay.Mode) string {
	var output strings.Builder
	fmt.Fprintf(&output, "PROJECT: %s\n", projectID)
	shown := 0
	for _, summary := range plansSummaries(summaries, all, closed) {
		if shown == 0 {
			output.WriteString("INITIATIVES:\n")
		}
		shown++
		fmt.Fprintf(&output, "- [%s] %s [id:%s] pending:%d active:%d completed:%d blocked:%d\n",
			strings.ToUpper(string(summary.Initiative.Status)),
			summary.Initiative.Name,
			display.Format(summary.Initiative.ID),
			summary.Pending,
			summary.Active,
			summary.Completed,
			summary.Blocked,
		)
		if summary.Initiative.Metadata.Goal != "" {
			fmt.Fprintf(&output, "  Goal: %s\n", summary.Initiative.Metadata.Goal)
		}
	}
	if shown == 0 {
		output.WriteString("No initiatives found.\n")
	}
	return output.String()
}

func renderPonder(store *sqlite.Store, opts *config.AppOptions, all bool, withBacklog bool, table bool, force bool) error {
	cacheKey := ponderCacheKey(all, withBacklog, table)
	ctx := opts.Context()
	if !force {
		found, err := textReportCached(ctx, store, opts, cacheKey)
		if err != nil {
			return err
		}
		if found {
			fmt.Fprintln(opts.Out(), "🐊 [cached] Ponder unchanged. Use --force to refresh.")
			return nil
		}
	}
	summaries, tasks, err := store.ListInitiativesWithTasks(ctx, opts.ProjectID, withBacklog, true)
	if err != nil {
		return err
	}
	focus, err := store.LoadFocus(ctx, opts.ProjectID, opts.SessionID)
	if err != nil {
		return err
	}
	output, err := renderDashboard(ctx, store, opts, summaries, tasks, focus, all, table, true)
	if err != nil {
		return err
	}
	fmt.Fprint(opts.Out(), output)
	return storeTextReportCache(ctx, store, opts, cacheKey, 10*time.Minute)
}

func ponderCacheKey(all bool, withBacklog bool, table bool) string {
	cacheKey := "ponder"
	if all {
		cacheKey += "_all"
	}
	if withBacklog {
		cacheKey += "_backlog"
	}
	if table {
		cacheKey += "_table"
	}
	return cacheKey
}

// visibleSummaries keeps the focused initiative and the plans of interest
// when interests are set, and returns the focused initiative name.
func visibleSummaries(summaries []task.InitiativeSummary, focus task.FocusState, showAll bool) ([]task.InitiativeSummary, string) {
	focusedName := ""
	for _, summary := range summaries {
		if summary.Initiative.ID == focus.InitiativeID {
			focusedName = summary.Initiative.Name
			break
		}
	}
	visible := make([]task.InitiativeSummary, 0, len(summaries))
	for _, summary := range summaries {
		if !showAll && len(focus.PlansOfInterest) > 0 && summary.Initiative.Name != focusedName && !containsString(focus.PlansOfInterest, summary.Initiative.Name) {
			continue
		}
		visible = append(visible, summary)
	}
	return visible, focusedName
}

func groupTasksByInitiative(tasks []task.Task) map[string][]task.Task {
	grouped := make(map[string][]task.Task)
	for _, current := range tasks {
		grouped[current.InitiativeID] = append(grouped[current.InitiativeID], current)
	}
	return grouped
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
