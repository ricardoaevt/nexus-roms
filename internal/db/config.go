package db

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
)

// GetConfigWithError returns the value stored under key.
//
// A missing key is not a failure: defaultValue is returned without an error.
// Any other database failure is returned to the caller, so it can never be
// mistaken for a missing key.
func (db *DB) GetConfigWithError(key string, defaultValue string) (string, error) {
	query := `SELECT value FROM config WHERE key = ?`
	row := db.Conn.QueryRow(query, key)

	var value string
	if err := row.Scan(&value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return defaultValue, nil
		}
		return defaultValue, fmt.Errorf("read config %q: %w", key, err)
	}
	return value, nil
}

// GetConfig returns the value stored under key, or defaultValue when the key
// is missing. It is the compatibility wrapper for the callers that cannot
// handle an error: the failure is reported through the log, so it is never
// silent.
//
// Deprecated: use GetConfigWithError so the failure can be handled explicitly.
func (db *DB) GetConfig(key string, defaultValue string) string {
	value, err := db.GetConfigWithError(key, defaultValue)
	if err != nil {
		slog.Error("could not read the config", "key", key, "error", err)
	}
	return value
}

func (db *DB) SaveConfig(key, value string) error {
	query := `INSERT INTO config (key, value, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)
	          ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`
	_, err := db.Conn.Exec(query, key, value)
	return err
}
