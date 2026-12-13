package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed migrations/001_initial_schema.sql
var initialSchema string

//go:embed migrations/002_attempts.sql
var attemptsSchema string

type DB struct {
	Conn *sql.DB
}

func InitDB(dbPath string) (*DB, error) {
	// Asegurar que el directorio existe
	dir := filepath.Dir(dbPath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("error al crear directorio de base de datos: %w", err)
		}
	}

	// Pragma settings travel in the DSN so the sqlite driver applies them to
	// every pooled connection: busy_timeout avoids SQLITE_BUSY errors when the
	// worker pool writes concurrently, and foreign_keys enforcement is a
	// per-connection setting (a single conn.Exec PRAGMA would only cover the
	// one pooled connection that ran it).
	dsn := dbPath + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("error al abrir base de datos: %w", err)
	}

	database := &DB{Conn: conn}

	if err := database.migrate(); err != nil {
		return nil, err
	}

	return database, nil
}

func (db *DB) migrate() error {
	_, err := db.Conn.Exec(initialSchema)
	if err != nil {
		return fmt.Errorf("error al ejecutar migración inicial: %w", err)
	}
	if err := db.migrateAttempts(); err != nil {
		return err
	}
	return nil
}

// migrateAttempts adds the attempt counter to the session_files table.
//
// The column is added only when it is missing: the check of PRAGMA
// table_info makes the migration idempotent, so opening a database that was
// already migrated (or a database created by an older version, which has no
// counter at all) never fails.
func (db *DB) migrateAttempts() error {
	exists, err := db.hasColumn("session_files", "attempts")
	if err != nil {
		return fmt.Errorf("error al comprobar la migración de intentos: %w", err)
	}
	if exists {
		return nil
	}
	if _, err := db.Conn.Exec(attemptsSchema); err != nil {
		return fmt.Errorf("error al ejecutar migración de intentos: %w", err)
	}
	return nil
}

// hasColumn reports whether the table already carries the given column.
//
// A failed introspection is reported to the caller: a migration that cannot
// check the schema must not be applied blindly.
func (db *DB) hasColumn(table, column string) (bool, error) {
	rows, err := db.Conn.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, fmt.Errorf("read the columns of %q: %w", table, err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, fmt.Errorf("read the columns of %q: %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	// Iteration errors are reported by rows.Err, they are not visible in the
	// scan of a single row.
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("read the columns of %q: %w", table, err)
	}
	return false, nil
}

func (db *DB) Close() error {
	return db.Conn.Close()
}
