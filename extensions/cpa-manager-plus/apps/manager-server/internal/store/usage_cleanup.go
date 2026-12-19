package store

import (
	"context"
	"errors"
	"strings"
)

const (
	usageCleanupAccountHistoryCheckpoint = "account_history"
	usageCleanupDashboardCheckpoint      = "dashboard_hourly"
)

// UsageCleanupResult describes a completed usage history cleanup.
type UsageCleanupResult struct {
	DeletedEvents   int64  `json:"deleted_events"`
	RemainingEvents int64  `json:"remaining_events"`
	CutoffMS        *int64 `json:"cutoff_ms,omitempty"`
	DeletedAll      bool   `json:"deleted_all"`
	Compacted       bool   `json:"compacted"`
	CompactError    string `json:"compact_error,omitempty"`
}

// CleanupUsage removes request history and invalidates derived rollups.
// beforeMS is exclusive: events with timestamp_ms < beforeMS are removed.
// When deleteAll is true, all request events are removed and beforeMS is ignored.
func (s *Store) CleanupUsage(ctx context.Context, beforeMS int64, deleteAll bool) (UsageCleanupResult, error) {
	if s == nil || s.db == nil {
		return UsageCleanupResult{}, errors.New("usage store is not initialized")
	}
	if !deleteAll && beforeMS <= 0 {
		return UsageCleanupResult{}, errors.New("beforeMS must be greater than 0 when deleteAll is false")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UsageCleanupResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var deleted int64
	if deleteAll {
		result, errExec := tx.ExecContext(ctx, `delete from usage_events`)
		if errExec != nil {
			return UsageCleanupResult{}, errExec
		}
		deleted, err = result.RowsAffected()
	} else {
		result, errExec := tx.ExecContext(ctx, `delete from usage_events where timestamp_ms < ?`, beforeMS)
		if errExec != nil {
			return UsageCleanupResult{}, errExec
		}
		deleted, err = result.RowsAffected()
	}
	if err != nil {
		return UsageCleanupResult{}, err
	}

	if deleted > 0 || deleteAll {
		// Rollups contain totals for deleted events. Reset them so the workers
		// rebuild only from the remaining usage_events rows.
		for _, statement := range []string{
			`delete from usage_account_model_rollups`,
			`delete from usage_dashboard_hourly_rollups`,
			`delete from usage_rollup_checkpoints where name in (?, ?)`,
		} {
			if statement == `delete from usage_rollup_checkpoints where name in (?, ?)` {
				if _, err = tx.ExecContext(ctx, statement, usageCleanupAccountHistoryCheckpoint, usageCleanupDashboardCheckpoint); err != nil {
					return UsageCleanupResult{}, err
				}
				continue
			}
			if _, err = tx.ExecContext(ctx, statement); err != nil {
				return UsageCleanupResult{}, err
			}
		}
	}

	var remaining int64
	if err = tx.QueryRowContext(ctx, `select count(*) from usage_events`).Scan(&remaining); err != nil {
		return UsageCleanupResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return UsageCleanupResult{}, err
	}

	result := UsageCleanupResult{
		DeletedEvents:   deleted,
		RemainingEvents: remaining,
		DeletedAll:      deleteAll,
	}
	if !deleteAll {
		cutoff := beforeMS
		result.CutoffMS = &cutoff
	}
	if deleted == 0 {
		return result, nil
	}

	// Deleting rows does not immediately release SQLite file pages. Compact the
	// database after the transaction so the cleanup also reduces disk usage.
	if _, err = s.db.ExecContext(ctx, `pragma wal_checkpoint(truncate)`); err != nil {
		result.CompactError = err.Error()
		return result, nil
	}
	if _, err = s.db.ExecContext(ctx, `vacuum`); err != nil {
		result.CompactError = strings.TrimSpace(err.Error())
		return result, nil
	}
	result.Compacted = true
	return result, nil
}
