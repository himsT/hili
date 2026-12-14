package app

import (
	"context"
	"time"
)

// CleanupAuditLogs deletes rows older than site_settings.audit_log_retention_days.
// A null or non-positive setting means keep everything.
func (a *App) CleanupAuditLogs(ctx context.Context) (int64, error) {
	var days *int
	if err := a.SiteSetting(ctx, "audit_log_retention_days", &days); err != nil {
		return 0, nil
	}
	if days == nil || *days <= 0 {
		return 0, nil
	}
	tag, err := a.DB.Admin.Exec(ctx,
		`DELETE FROM audit_logs WHERE created_at < now() - make_interval(days => $1)`, *days)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// StartAuditCleanup runs the retention pass every six hours until ctx ends.
func (a *App) StartAuditCleanup(ctx context.Context) {
	go func() {
		timer := time.NewTicker(6 * time.Hour)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				_, _ = a.CleanupAuditLogs(ctx)
			}
		}
	}()
}
