package cli

import (
	"fmt"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/storage/sqlite"
)

// openStore opens the project database for a command that reads tasks, and
// settles how that command shows their UUIDs before anything is touched.
func openStore(opts *config.AppOptions) (*sqlite.Store, error) {
	if err := config.ResolveUUIDDisplay(opts); err != nil {
		return nil, err
	}
	store, _, err := settleStore(opts)
	return store, err
}

// settleStore opens the project database after moving one left at the legacy
// path, and reports whether that move happened.
func settleStore(opts *config.AppOptions) (*sqlite.Store, bool, error) {
	moved, err := sqlite.MoveLegacyDatabase(opts.LegacyDatabasePath, opts.DatabasePath)
	if err != nil {
		return nil, false, err
	}
	if moved {
		fmt.Fprintf(opts.Stdout, "Moved legacy database to %s\n", opts.DatabasePath)
	}

	store, err := sqlite.OpenWithMigrationNotice(opts.Context(), opts.DatabasePath, func(info sqlite.MigrationInfo) error {
		_, err := fmt.Fprintf(opts.Err(), "Schema upgrade required: v%d -> v%d; applying embedded migrations.\n", info.PreviousVersion, info.CurrentVersion)
		return err
	}, opts.DisplayMode)
	if err != nil {
		return nil, moved, fmt.Errorf("open project database: %w", err)
	}
	return store, moved, nil
}
