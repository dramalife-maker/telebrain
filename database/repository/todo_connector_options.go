package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"telebrain/database/models"
	"telebrain/domain/todosync"

	"gorm.io/gorm"
)

var _ todosync.OptionStore = (*SyncRepository)(nil)

// optionsSourceHash is the hash of the options source of the named parameter in the stored params JSON of a
// connector; ok is false when there is no such parameter or it has no options source.
func optionsSourceHash(paramsJSON, name string) (hash string, ok bool, err error) {
	var params []todosync.Param
	if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
		return "", false, fmt.Errorf("參數定義無法解析：%w", err)
	}
	for _, param := range params {
		if param.Name == name && param.OptionsSource != nil {
			return todosync.SourceHash(*param.OptionsSource), true, nil
		}
	}
	return "", false, nil
}

// requireSource fails with todosync.ErrOptionsGone when the connector or its parameter is gone and with
// todosync.ErrOptionsStale when the parameter's options source no longer has the hash.
func requireSource(tx *gorm.DB, connectorID int64, param, sourceHash string) error {
	var stored []string
	if err := tx.Raw("SELECT params FROM todo_connectors WHERE id = ?", connectorID).Scan(&stored).Error; err != nil {
		return fmt.Errorf("read the params of connector %d: %w", connectorID, err)
	}
	if len(stored) == 0 {
		return todosync.ErrOptionsGone
	}
	current, found, err := optionsSourceHash(stored[0], param)
	switch {
	case err != nil:
		return err
	case !found:
		return todosync.ErrOptionsGone
	case current != sourceHash:
		return todosync.ErrOptionsStale
	}
	return nil
}

func translateOptionsWrite(err error) error {
	if errors.Is(err, todosync.ErrOptionsGone) || errors.Is(err, todosync.ErrOptionsStale) {
		return err
	}
	return translateForeignKey(err, todosync.ErrOptionsGone)
}

type optionRow struct {
	Value string
	Label string
}

// ReplaceOptions implements todosync.OptionStore.
func (repository *SyncRepository) ReplaceOptions(ctx context.Context, connectorID int64, param, sourceHash string, options []todosync.Option, at time.Time) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireSource(tx, connectorID, param, sourceHash); err != nil {
			return err
		}
		var stored []optionRow
		if err := tx.Raw(`SELECT value, label FROM todo_connector_param_options WHERE connector_id = ? AND param_name = ? ORDER BY sort_order`, connectorID, param).Scan(&stored).Error; err != nil {
			return err
		}
		unchanged := slices.EqualFunc(stored, options, func(row optionRow, option todosync.Option) bool {
			return row.Value == option.Value && row.Label == option.Label
		})
		// an upsert, never a delete and insert: removing the fetch row would remove its options
		if err := tx.Exec(`INSERT INTO todo_connector_param_option_fetches (connector_id, param_name, source_hash, attempted_at, fetched_at, last_error)
			VALUES (?, ?, ?, ?, ?, NULL) ON CONFLICT(connector_id, param_name) DO UPDATE SET
			source_hash = excluded.source_hash, attempted_at = excluded.attempted_at, fetched_at = excluded.fetched_at, last_error = NULL`,
			connectorID, param, sourceHash, models.Time{Time: at}, models.Time{Time: at}).Error; err != nil {
			return err
		}
		if unchanged {
			return nil
		}
		if err := tx.Exec(`DELETE FROM todo_connector_param_options WHERE connector_id = ? AND param_name = ?`, connectorID, param).Error; err != nil {
			return err
		}
		for position, option := range options {
			if err := tx.Exec(`INSERT INTO todo_connector_param_options (connector_id, param_name, value, label, sort_order) VALUES (?, ?, ?, ?, ?)`,
				connectorID, param, option.Value, option.Label, position).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("store the options of %s of connector %d: %w", param, connectorID, translateOptionsWrite(err))
	}
	return nil
}

// RecordFetchError implements todosync.OptionStore.
func (repository *SyncRepository) RecordFetchError(ctx context.Context, connectorID int64, param, sourceHash, message string, at time.Time) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireSource(tx, connectorID, param, sourceHash); err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO todo_connector_param_option_fetches (connector_id, param_name, source_hash, attempted_at, fetched_at, last_error)
			VALUES (?, ?, ?, ?, NULL, ?) ON CONFLICT(connector_id, param_name) DO UPDATE SET
			attempted_at = excluded.attempted_at, last_error = excluded.last_error`,
			connectorID, param, sourceHash, models.Time{Time: at}, message).Error
	})
	if err != nil {
		return fmt.Errorf("record the failed fetch of %s of connector %d: %w", param, connectorID, translateOptionsWrite(err))
	}
	return nil
}

type fetchRow struct {
	ConnectorID int64
	ParamName   string
	FetchedAt   *models.Time
	LastError   *string
}

type cachedOptionRow struct {
	ConnectorID int64
	ParamName   string
	Value       string
	Label       string
}

// OptionsByConnectors implements todosync.OptionStore: two queries however many connectors there are.
func (repository *SyncRepository) OptionsByConnectors(ctx context.Context, connectorIDs []int64) (map[int64]map[string]todosync.ParamOptions, error) {
	return loadOptions(ctx, repository.db, connectorIDs)
}

// loadOptions reads the cached options of the connectors by connector id and parameter name.
func loadOptions(ctx context.Context, db *gorm.DB, connectorIDs []int64) (map[int64]map[string]todosync.ParamOptions, error) {
	result := map[int64]map[string]todosync.ParamOptions{}
	if len(connectorIDs) == 0 {
		return result, nil
	}
	var fetches []fetchRow
	if err := db.WithContext(ctx).Raw(`SELECT connector_id, param_name, fetched_at, last_error FROM todo_connector_param_option_fetches WHERE connector_id IN ?`, connectorIDs).Scan(&fetches).Error; err != nil {
		return nil, fmt.Errorf("list the option fetches: %w", err)
	}
	var options []cachedOptionRow
	if err := db.WithContext(ctx).Raw(`SELECT connector_id, param_name, value, label FROM todo_connector_param_options WHERE connector_id IN ? ORDER BY connector_id, param_name, sort_order`, connectorIDs).Scan(&options).Error; err != nil {
		return nil, fmt.Errorf("list the cached options: %w", err)
	}
	for _, fetch := range fetches {
		state := todosync.ParamOptions{Options: []todosync.Option{}, Error: fetch.LastError}
		if fetch.FetchedAt != nil {
			fetchedAt := fetch.FetchedAt.Time
			state.FetchedAt = &fetchedAt
		}
		if result[fetch.ConnectorID] == nil {
			result[fetch.ConnectorID] = map[string]todosync.ParamOptions{}
		}
		result[fetch.ConnectorID][fetch.ParamName] = state
	}
	for _, option := range options {
		state, found := result[option.ConnectorID][option.ParamName]
		if !found {
			continue
		}
		state.Options = append(state.Options, todosync.Option{Value: option.Value, Label: option.Label})
		result[option.ConnectorID][option.ParamName] = state
	}
	return result, nil
}

// pruneOptionFetches deletes the fetch rows of a connector whose parameter is gone, has no options source or has a
// different one than paramsJSON says; the foreign key deletes their options.
func pruneOptionFetches(tx *gorm.DB, connectorID int64, paramsJSON string) error {
	var params []todosync.Param
	if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
		return fmt.Errorf("參數定義無法解析：%w", err)
	}
	wanted := map[string]string{}
	for _, param := range params {
		if param.OptionsSource != nil {
			wanted[param.Name] = todosync.SourceHash(*param.OptionsSource)
		}
	}
	var stored []struct{ ParamName, SourceHash string }
	if err := tx.Raw(`SELECT param_name, source_hash FROM todo_connector_param_option_fetches WHERE connector_id = ?`, connectorID).Scan(&stored).Error; err != nil {
		return fmt.Errorf("list the option fetches of connector %d: %w", connectorID, err)
	}
	for _, row := range stored {
		if hash, kept := wanted[row.ParamName]; kept && hash == row.SourceHash {
			continue
		}
		if err := tx.Exec(`DELETE FROM todo_connector_param_option_fetches WHERE connector_id = ? AND param_name = ?`, connectorID, row.ParamName).Error; err != nil {
			return fmt.Errorf("drop the cached options of %s of connector %d: %w", row.ParamName, connectorID, err)
		}
	}
	return nil
}
