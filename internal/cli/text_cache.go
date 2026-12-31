package cli

import (
	"context"
	"time"

	"github.com/jacazul-ai/flow/internal/config"
	"github.com/jacazul-ai/flow/internal/storage/sqlite"
)

const textUUIDMarker = "uuid-display:"

func textReportCached(ctx context.Context, store *sqlite.Store, opts *config.AppOptions, key string) (bool, error) {
	value, found, err := store.GetCache(ctx, opts.ProjectID, opts.SessionID, key, time.Now().UTC())
	if err != nil || !found {
		return false, err
	}
	return value == textUUIDMarker+string(opts.DisplayMode), nil
}

func storeTextReportCache(ctx context.Context, store *sqlite.Store, opts *config.AppOptions, key string, ttl time.Duration) error {
	// Text reports only need to know what was last shown; persisting the
	// rendered string would store truncated references as content.
	return store.SetCache(ctx, opts.ProjectID, opts.SessionID, key, textUUIDMarker+string(opts.DisplayMode), time.Now().UTC().Add(ttl))
}
