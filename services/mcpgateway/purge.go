package mcpgateway

import (
	"context"
	"log/slog"
	"time"

	"telebrain/domain/mcpclient"
)

// PurgeInterval is how often the old records are deleted while the gateway runs.
const PurgeInterval = 24 * time.Hour

// KeepPurging deletes the records past their retention, at once and then every interval, until ctx is done.
func KeepPurging(ctx context.Context, clients mcpclient.Repository, now func() time.Time, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		at := now()
		if err := clients.Purge(ctx, at.Add(-mcpclient.CallRetention), at.Add(-mcpclient.KeyRetention)); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "could not purge the external mcp records", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
