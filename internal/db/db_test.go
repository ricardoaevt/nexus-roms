package db_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"romsRename/internal/db"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inMemoryDB = ":memory:"

func TestDBSessions(t *testing.T) {
	database, err := db.InitDB(inMemoryDB)
	assert.NoError(t, err)
	defer database.Close()

	t.Run("Create and Get Latest Session", func(t *testing.T) {
		id, err := database.CreateSession("/root/path")
		assert.NoError(t, err)
		assert.Greater(t, id, int64(0))

		latest, err := database.GetLatestSession()
		assert.NoError(t, err)
		assert.Equal(t, "/root/path", latest.RootPath)
		assert.Equal(t, "running", latest.Status)
	})

	t.Run("Add File and Update Metadata", func(t *testing.T) {
		sessionID, _ := database.CreateSession("/path")
		file := db.SessionFile{
			SessionID:    sessionID,
			RelativePath: "game.sfc",
			Filename:     "game.sfc",
		}
		fileID, err := database.AddFile(file)
		assert.NoError(t, err)

		// Fetch and update
		pending, err := database.GetPendingFiles(sessionID)
		assert.NoError(t, err)
		assert.Len(t, pending, 1)

		f := pending[0]
		f.Status = "found"
		err = database.UpdateFileMetadata(f)
		assert.NoError(t, err)

		updated, err := database.GetFileByID(fileID)
		assert.NoError(t, err)
		assert.Equal(t, "found", updated.Status)
	})

	t.Run("Update Session Status and Progress", func(t *testing.T) {
		sessionID, _ := database.CreateSession("/status_path")
		err := database.UpdateSessionStatus(sessionID, "paused")
		assert.NoError(t, err)

		latest, _ := database.GetLatestSession()
		assert.Equal(t, "paused", latest.Status)

		_, done, failed, err := database.GetSessionProgress(sessionID)
		assert.NoError(t, err)
		assert.Equal(t, 0, done)
		assert.Equal(t, 0, failed)
	})
}

// Rule 1: the session that owns a file must be reachable by its id, so the
// rename of a file can use the root path of its own session.
func TestGetSessionByIDReturnsTheOwningSession(t *testing.T) {
	database, err := db.InitDB(inMemoryDB)
	require.NoError(t, err)
	defer database.Close()

	firstID, err := database.CreateSession("/root/first")
	require.NoError(t, err)
	secondID, err := database.CreateSession("/root/second")
	require.NoError(t, err)

	first, err := database.GetSessionByID(firstID)
	require.NoError(t, err)
	assert.Equal(t, "/root/first", first.RootPath,
		"the root path of the requested session must be returned")
	assert.Equal(t, firstID, first.ID)

	second, err := database.GetSessionByID(secondID)
	require.NoError(t, err)
	assert.Equal(t, "/root/second", second.RootPath,
		"the root path of an older session must not be replaced by the one of the latest session")

	_, err = database.GetSessionByID(99999)
	assert.Error(t, err, "a missing session must be reported instead of being replaced by another session")
}

// Rule 2: the paths of a file must be persisted after a rename, so the
// database keeps matching the disk.
func TestUpdateFilePathsPersistsTheNewPaths(t *testing.T) {
	database, err := db.InitDB(inMemoryDB)
	require.NoError(t, err)
	defer database.Close()

	sessionID, err := database.CreateSession("/root/path")
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "roms/old.sfc",
		Filename:     "old.sfc",
	})
	require.NoError(t, err)

	err = database.UpdateFilePaths(fileID, "roms/new.sfc", "new.sfc",
		sql.NullString{String: "roms/pack.zip", Valid: true})
	require.NoError(t, err)

	updated, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	assert.Equal(t, "roms/new.sfc", updated.RelativePath)
	assert.Equal(t, "new.sfc", updated.Filename)
	require.True(t, updated.ContainerPath.Valid)
	assert.Equal(t, "roms/pack.zip", updated.ContainerPath.String)
}

// Regla (S6): las consultas que releen un fichero cargan todas las columnas
// que UpdateFileMetadata escribe. Un fichero releído no puede perder sus
// huellas ni sus metadatos: el ciclo leer → escribir los borraría.
func TestReadingAFileKeepsItsHashesAndMetadata(t *testing.T) {
	t.Run("the pending files carry the hashes and the metadata", func(t *testing.T) {
		database, err := db.InitDB(inMemoryDB)
		require.NoError(t, err)
		defer database.Close()

		sessionID, err := database.CreateSession("/roms")
		require.NoError(t, err)
		fileID, err := database.AddFile(db.SessionFile{
			SessionID:    sessionID,
			RelativePath: "game.sfc",
			Filename:     "game.sfc",
		})
		require.NoError(t, err)

		// El fichero ya fue buscado: tiene huellas, metadatos y el motivo
		// por el que no se identificó.
		require.NoError(t, database.UpdateFileMetadata(db.SessionFile{
			ID:              fileID,
			SessionID:       sessionID,
			RelativePath:    "game.sfc",
			Filename:        "game.sfc",
			HashMD5:         sql.NullString{String: "d41d8cd98f00b204e9800998ecf8427e", Valid: true},
			HashSHA1:        sql.NullString{String: "da39a3ee5e6b4b0d3255bfef95601890afd80709", Valid: true},
			HashCRC32:       sql.NullString{String: "d87f7e0c", Valid: true},
			NameMetadata:    sql.NullString{String: "Super Mario World", Valid: true},
			RegionMetadata:  sql.NullString{String: "USA", Valid: true},
			YearMetadata:    sql.NullString{String: "1990", Valid: true},
			CompanyMetadata: sql.NullString{String: "Nintendo", Valid: true},
			NewName:         sql.NullString{String: "Super Mario World (USA)", Valid: true},
			Status:          "not_found",
			ErrorMessage:    sql.NullString{String: "the provider does not know the game", Valid: true},
		}))

		pending, err := database.GetPendingFiles(sessionID)
		require.NoError(t, err)
		require.Len(t, pending, 1)

		reloaded := pending[0]
		assert.Equal(t, "d41d8cd98f00b204e9800998ecf8427e", reloaded.HashMD5.String,
			"the pending file must carry its md5")
		assert.Equal(t, "da39a3ee5e6b4b0d3255bfef95601890afd80709", reloaded.HashSHA1.String,
			"the pending file must carry its sha1")
		assert.Equal(t, "d87f7e0c", reloaded.HashCRC32.String,
			"the pending file must carry its crc32")
		assert.Equal(t, "Super Mario World", reloaded.NameMetadata.String,
			"the pending file must carry its name")
		assert.Equal(t, "USA", reloaded.RegionMetadata.String,
			"the pending file must carry its region")
		assert.Equal(t, "1990", reloaded.YearMetadata.String,
			"the pending file must carry its year")
		assert.Equal(t, "Nintendo", reloaded.CompanyMetadata.String,
			"the pending file must carry its company")
		assert.Equal(t, "Super Mario World (USA)", reloaded.NewName.String,
			"the pending file must carry the name the renamer proposed")
		assert.Equal(t, "the provider does not know the game", reloaded.ErrorMessage.String,
			"the pending file must carry the reason of its last outcome")

		// El ciclo leer → escribir no puede borrar lo que hay en la base de
		// datos: es lo que hace el renombrado con el fichero releído.
		require.NoError(t, database.UpdateFileMetadata(reloaded))

		var hashMD5, hashSHA1, hashCRC32 sql.NullString
		var nameMetadata, regionMetadata, yearMetadata, companyMetadata sql.NullString
		var newName, errorMessage sql.NullString
		require.NoError(t, database.Conn.QueryRow(
			`SELECT hash_md5, hash_sha1, hash_crc32, name_metadata, region_metadata,
				year_metadata, company_metadata, new_name, error_message
			FROM session_files WHERE id = ?`, fileID).
			Scan(&hashMD5, &hashSHA1, &hashCRC32, &nameMetadata, &regionMetadata,
				&yearMetadata, &companyMetadata, &newName, &errorMessage))
		assert.Equal(t, "d41d8cd98f00b204e9800998ecf8427e", hashMD5.String,
			"the md5 must survive the read and write cycle")
		assert.Equal(t, "da39a3ee5e6b4b0d3255bfef95601890afd80709", hashSHA1.String,
			"the sha1 must survive the read and write cycle")
		assert.Equal(t, "d87f7e0c", hashCRC32.String,
			"the crc32 must survive the read and write cycle")
		assert.Equal(t, "Super Mario World", nameMetadata.String,
			"the name must survive the read and write cycle")
		assert.Equal(t, "USA", regionMetadata.String,
			"the region must survive the read and write cycle")
		assert.Equal(t, "1990", yearMetadata.String,
			"the year must survive the read and write cycle")
		assert.Equal(t, "Nintendo", companyMetadata.String,
			"the company must survive the read and write cycle")
		assert.Equal(t, "Super Mario World (USA)", newName.String,
			"the proposed name must survive the read and write cycle")
		assert.Equal(t, "the provider does not know the game", errorMessage.String,
			"the reason must survive the read and write cycle")
	})

	t.Run("a file read by id carries the hashes and the metadata", func(t *testing.T) {
		database, err := db.InitDB(inMemoryDB)
		require.NoError(t, err)
		defer database.Close()

		sessionID, err := database.CreateSession("/roms")
		require.NoError(t, err)
		fileID, err := database.AddFile(db.SessionFile{
			SessionID:    sessionID,
			RelativePath: "game.sfc",
			Filename:     "game.sfc",
		})
		require.NoError(t, err)

		require.NoError(t, database.UpdateFileMetadata(db.SessionFile{
			ID:              fileID,
			SessionID:       sessionID,
			RelativePath:    "game.sfc",
			Filename:        "game.sfc",
			HashMD5:         sql.NullString{String: "d41d8cd98f00b204e9800998ecf8427e", Valid: true},
			HashSHA1:        sql.NullString{String: "da39a3ee5e6b4b0d3255bfef95601890afd80709", Valid: true},
			HashCRC32:       sql.NullString{String: "d87f7e0c", Valid: true},
			NameMetadata:    sql.NullString{String: "Super Mario World", Valid: true},
			RegionMetadata:  sql.NullString{String: "USA", Valid: true},
			YearMetadata:    sql.NullString{String: "1990", Valid: true},
			CompanyMetadata: sql.NullString{String: "Nintendo", Valid: true},
			NewName:         sql.NullString{String: "Super Mario World (USA)", Valid: true},
			Status:          "found",
			ErrorMessage:    sql.NullString{String: "the provider did not answer", Valid: true},
		}))

		reloaded, err := database.GetFileByID(fileID)
		require.NoError(t, err)
		assert.Equal(t, "d41d8cd98f00b204e9800998ecf8427e", reloaded.HashMD5.String,
			"the file must carry its md5")
		assert.Equal(t, "da39a3ee5e6b4b0d3255bfef95601890afd80709", reloaded.HashSHA1.String,
			"the file must carry its sha1")
		assert.Equal(t, "d87f7e0c", reloaded.HashCRC32.String,
			"the file must carry its crc32")
		assert.Equal(t, "Super Mario World", reloaded.NameMetadata.String,
			"the file must carry its name")
		assert.Equal(t, "USA", reloaded.RegionMetadata.String,
			"the file must carry its region")
		assert.Equal(t, "1990", reloaded.YearMetadata.String,
			"the file must carry its year")
		assert.Equal(t, "Nintendo", reloaded.CompanyMetadata.String,
			"the file must carry its company")
		assert.Equal(t, "Super Mario World (USA)", reloaded.NewName.String,
			"the file must carry the name the renamer proposed")
		assert.Equal(t, "the provider did not answer", reloaded.ErrorMessage.String,
			"the file must carry the reason of its last outcome")

		// El renombrado escribe el fichero que ha releído: sus huellas y sus
		// metadatos no pueden desaparecer por el camino.
		require.NoError(t, database.UpdateFileMetadata(*reloaded))

		var hashMD5, nameMetadata, regionMetadata sql.NullString
		require.NoError(t, database.Conn.QueryRow(
			`SELECT hash_md5, name_metadata, region_metadata FROM session_files WHERE id = ?`, fileID).
			Scan(&hashMD5, &nameMetadata, &regionMetadata))
		assert.Equal(t, "d41d8cd98f00b204e9800998ecf8427e", hashMD5.String,
			"the md5 must survive the read and write cycle")
		assert.Equal(t, "Super Mario World", nameMetadata.String,
			"the name must survive the read and write cycle")
		assert.Equal(t, "USA", regionMetadata.String,
			"the region must survive the read and write cycle")
	})
}

func TestDBConfig(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	t.Run("Get and Save Config", func(t *testing.T) {
		val := database.GetConfig("key", "default")
		assert.Equal(t, "default", val)

		err := database.SaveConfig("key", "new_value")
		assert.NoError(t, err)

		val = database.GetConfig("key", "default")
		assert.Equal(t, "new_value", val)
	})
}

// Rule 4: DSN pragmas must be active on every pooled connection, not just the
// one that ran a bare PRAGMA statement at init time.
func TestDSMPragmasActiveOnPooledConnections(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "pragmas.db"))
	require.NoError(t, err)
	defer database.Close()

	database.Conn.SetMaxOpenConns(4)

	// Hold two connections open at the same time so they cannot be the same
	// pooled connection.
	ctx := context.Background()
	conn1, err := database.Conn.Conn(ctx)
	require.NoError(t, err)
	conn2, err := database.Conn.Conn(ctx)
	require.NoError(t, err)
	defer conn1.Close()
	defer conn2.Close()

	for i, conn := range []*sql.Conn{conn1, conn2} {
		var foreignKeys, busyTimeout int
		require.NoError(t, conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys),
			"connection %d: PRAGMA foreign_keys must be readable", i)
		require.NoError(t, conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout),
			"connection %d: PRAGMA busy_timeout must be readable", i)
		assert.Equal(t, 1, foreignKeys, "connection %d: foreign_keys must be enforced", i)
		assert.Equal(t, 5000, busyTimeout, "connection %d: busy_timeout must be active", i)
	}
}

// Rule 4: foreign key enforcement must be functional on any connection used by
// the pool (an insert referencing a missing session must fail).
func TestForeignKeyEnforcementOnNewConnections(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "fk.db"))
	require.NoError(t, err)
	defer database.Close()

	database.Conn.SetMaxOpenConns(4)

	ctx := context.Background()
	conn, err := database.Conn.Conn(ctx)
	require.NoError(t, err)
	defer conn.Close()

	_, err = conn.ExecContext(ctx, `INSERT INTO session_files (session_id, relative_path, filename, status)
		VALUES (99999, 'missing.sfc', 'missing.sfc', 'pending')`)
	assert.Error(t, err, "insert with a dangling session_id must violate the foreign key")
}

// Rule 1: a corrupt ciphertext must not yield a silent empty password: the
// decryption failure has to be reported to the caller.
func TestGetCredentialsReportsDecryptionFailure(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "corrupt-creds.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider: "screenscraper",
		Username: "dev",
		Password: "super-secret-password",
	}))

	// Corrupt the stored ciphertext so it can no longer be decrypted.
	_, err = database.Conn.Exec(
		`UPDATE api_credentials SET password = ? WHERE provider = ?`,
		"corrupted-ciphertext", "screenscraper")
	require.NoError(t, err)

	creds, err := database.GetCredentials("screenscraper")

	assert.Error(t, err, "a failed decryption must be reported")
	assert.Nil(t, creds, "no credentials must be returned when the decryption fails")
}

// Rule 1: a failed config read must be reported instead of being silently
// replaced by the default value.
func TestGetConfigWithErrorPropagatesDatabaseFailure(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "config-failure.db"))
	require.NoError(t, err)
	require.NoError(t, database.Close())

	value, err := database.GetConfigWithError("naming_template", "{Name} ({Region})")

	assert.Error(t, err, "a failed config read must be reported")
	assert.Equal(t, "{Name} ({Region})", value)
}

// Rule 1: a missing key is not a failure: the default value is returned.
func TestGetConfigWithErrorReturnsDefaultForMissingKey(t *testing.T) {
	database, err := db.InitDB(inMemoryDB)
	require.NoError(t, err)
	defer database.Close()

	value, err := database.GetConfigWithError("missing", "default")

	assert.NoError(t, err, "a missing key is not a failure")
	assert.Equal(t, "default", value)
}

// Rule (T5a): the done counter of a session must only count the files that
// reached a successful outcome (found or renamed). A file that was never
// identified (not_found) or that failed (error) is not done: counting it as
// done makes the progress bar lie about the state of the session.
func TestGetSessionProgressCountsOnlyTheIdentifiedFiles(t *testing.T) {
	database, err := db.InitDB(inMemoryDB)
	require.NoError(t, err)
	defer database.Close()

	sessionID, err := database.CreateSession("/roms")
	require.NoError(t, err)

	for _, status := range []string{"found", "renamed", "not_found", "error"} {
		fileID, err := database.AddFile(db.SessionFile{
			SessionID:    sessionID,
			RelativePath: status + ".sfc",
			Filename:     status + ".sfc",
		})
		require.NoError(t, err)
		_, err = database.Conn.Exec(`UPDATE session_files SET status = ? WHERE id = ?`, status, fileID)
		require.NoError(t, err)
	}

	total, done, failed, err := database.GetSessionProgress(sessionID)
	require.NoError(t, err)
	assert.Equal(t, 4, total, "every file of the session must be counted")
	assert.Equal(t, 2, done, "only the identified files must count as done")
	assert.Equal(t, 2, failed, "the files without a successful outcome must be counted apart")
}

// Rule 1: the progress query must report failures instead of returning zeroes
// that hide a broken database.
func TestGetSessionProgressReportsDatabaseFailure(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "progress-failure.db"))
	require.NoError(t, err)
	sessionID, err := database.CreateSession("/progress")
	require.NoError(t, err)
	require.NoError(t, database.Close())

	total, done, failed, err := database.GetSessionProgress(sessionID)

	assert.Error(t, err, "a failed progress query must be reported")
	assert.Zero(t, total)
	assert.Zero(t, done)
	assert.Zero(t, failed)
}

// createLegacyDatabase creates a database with the schema of the first
// migration only: it is the state of a database created by an older version of
// the application.
func createLegacyDatabase(t *testing.T, path string) {
	t.Helper()

	schema, err := os.ReadFile(filepath.Join("migrations", "001_initial_schema.sql"))
	require.NoError(t, err, "the first migration must be readable")

	conn, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer conn.Close()

	_, err = conn.Exec(string(schema))
	require.NoError(t, err)
}

// Rule (T4b): the attempt counter must be added to a database created by an
// older version of the application, and the migration must be idempotent:
// opening the same database twice must not fail.
func TestMigrationAddsTheAttemptsColumnToAnExistingDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	createLegacyDatabase(t, dbPath)

	// A row of the old database, which must survive the migration untouched.
	conn, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = conn.Exec(`INSERT INTO sessions (id, root_path, status) VALUES (1, '/roms', 'running')`)
	require.NoError(t, err)
	_, err = conn.Exec(`INSERT INTO session_files (id, session_id, relative_path, filename, status)
		VALUES (1, 1, 'game.sfc', 'game.sfc', 'not_found')`)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	// The first open applies the migration.
	database, err := db.InitDB(dbPath)
	require.NoError(t, err)

	// The column exists and the existing rows keep the default counter.
	var attempts int
	require.NoError(t, database.Conn.QueryRow(`SELECT attempts FROM session_files WHERE id = 1`).Scan(&attempts),
		"the attempts column must exist after the migration")
	assert.Equal(t, 0, attempts, "the existing rows must keep the default counter")

	// The rows of the old database are still there.
	var count int
	require.NoError(t, database.Conn.QueryRow(`SELECT COUNT(*) FROM session_files`).Scan(&count))
	assert.Equal(t, 1, count, "the rows of the old database must survive the migration")

	require.NoError(t, database.Close())

	// The second open must not fail: the migration is idempotent.
	second, err := db.InitDB(dbPath)
	require.NoError(t, err, "the migration must be idempotent")
	defer second.Close()

	require.NoError(t, second.Conn.QueryRow(`SELECT attempts FROM session_files WHERE id = 1`).Scan(&attempts))
	assert.Equal(t, 0, attempts, "the counter must not change when the migration runs again")

	require.NoError(t, second.Conn.QueryRow(`SELECT COUNT(*) FROM session_files`).Scan(&count))
	assert.Equal(t, 1, count, "the rows must survive the second migration")
}

// Rule (T4b): the migration must be listed in the schema of the table, so the
// column can be found by the introspection of the database.
func TestMigrationAddsTheAttemptsColumnToTheTableInfo(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "table-info.db"))
	require.NoError(t, err)
	defer database.Close()

	rows, err := database.Conn.Query(`PRAGMA table_info(session_files)`)
	require.NoError(t, err)
	defer rows.Close()

	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		require.NoError(t, rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey))
		columns[name] = true
	}
	require.NoError(t, rows.Err())

	assert.True(t, columns["attempts"], "the session_files table must carry the attempts column")
}

// Rule (T4b): the pending files of a resumed session must leave out the files
// that already used every attempt they are allowed: a resumed session must not
// process the same failed file forever.
func TestPendingFilesLeaveOutTheFilesThatReachedTheMaxAttempts(t *testing.T) {
	t.Run("the default limit is three attempts", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "default-limit.db"))
		require.NoError(t, err)
		defer database.Close()

		sessionID, err := database.CreateSession("/roms")
		require.NoError(t, err)

		exhaustedID, err := database.AddFile(db.SessionFile{
			SessionID: sessionID, RelativePath: "old.sfc", Filename: "old.sfc",
		})
		require.NoError(t, err)
		freshID, err := database.AddFile(db.SessionFile{
			SessionID: sessionID, RelativePath: "new.sfc", Filename: "new.sfc",
		})
		require.NoError(t, err)

		// The old file already used the three attempts of the default limit.
		_, err = database.Conn.Exec(`UPDATE session_files SET attempts = 3 WHERE id = ?`, exhaustedID)
		require.NoError(t, err)

		pending, err := database.GetPendingFiles(sessionID)
		require.NoError(t, err)
		require.Len(t, pending, 1, "the file that reached the limit must not be queued again")
		assert.Equal(t, freshID, pending[0].ID, "the file below the limit must still be queued")
	})

	t.Run("the limit comes from the configuration", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "configured-limit.db"))
		require.NoError(t, err)
		defer database.Close()

		require.NoError(t, database.SaveConfig("max_attempts", "2"))

		sessionID, err := database.CreateSession("/roms")
		require.NoError(t, err)

		exhaustedID, err := database.AddFile(db.SessionFile{
			SessionID: sessionID, RelativePath: "old.sfc", Filename: "old.sfc",
		})
		require.NoError(t, err)
		freshID, err := database.AddFile(db.SessionFile{
			SessionID: sessionID, RelativePath: "new.sfc", Filename: "new.sfc",
		})
		require.NoError(t, err)

		_, err = database.Conn.Exec(`UPDATE session_files SET attempts = 2 WHERE id = ?`, exhaustedID)
		require.NoError(t, err)

		pending, err := database.GetPendingFiles(sessionID)
		require.NoError(t, err)
		require.Len(t, pending, 1, "the file that reached the configured limit must not be queued again")
		assert.Equal(t, freshID, pending[0].ID, "the file below the configured limit must still be queued")
	})

	t.Run("a limit of zero means no limit", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "no-limit.db"))
		require.NoError(t, err)
		defer database.Close()

		require.NoError(t, database.SaveConfig("max_attempts", "0"))

		sessionID, err := database.CreateSession("/roms")
		require.NoError(t, err)

		_, err = database.AddFile(db.SessionFile{
			SessionID: sessionID, RelativePath: "old.sfc", Filename: "old.sfc",
		})
		require.NoError(t, err)

		_, err = database.Conn.Exec(`UPDATE session_files SET attempts = 9 WHERE relative_path = 'old.sfc'`)
		require.NoError(t, err)

		pending, err := database.GetPendingFiles(sessionID)
		require.NoError(t, err)
		assert.Len(t, pending, 1, "a limit of zero must not leave the file out")
	})

	t.Run("the files that are already done are still left out", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "done-limit.db"))
		require.NoError(t, err)
		defer database.Close()

		sessionID, err := database.CreateSession("/roms")
		require.NoError(t, err)

		foundID, err := database.AddFile(db.SessionFile{
			SessionID: sessionID, RelativePath: "found.sfc", Filename: "found.sfc",
		})
		require.NoError(t, err)
		_, err = database.Conn.Exec(`UPDATE session_files SET status = 'found' WHERE id = ?`, foundID)
		require.NoError(t, err)

		pending, err := database.GetPendingFiles(sessionID)
		require.NoError(t, err)
		assert.Empty(t, pending, "a file that was already identified must not be queued again")
	})
}

// Rule (T4b): every processing attempt must be counted, so the counter of the
// file grows with every attempt.
func TestIncrementFileAttemptsCountsEveryAttempt(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "increment.db"))
	require.NoError(t, err)
	defer database.Close()

	sessionID, err := database.CreateSession("/roms")
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID: sessionID, RelativePath: "game.sfc", Filename: "game.sfc",
	})
	require.NoError(t, err)

	for expected := 1; expected <= 3; expected++ {
		attempts, err := database.IncrementFileAttempts(fileID)
		require.NoError(t, err)
		assert.Equal(t, expected, attempts, "every attempt must be counted")

		if expected == 1 {
			// The pending file carries the counter of the database.
			pending, err := database.GetPendingFiles(sessionID)
			require.NoError(t, err)
			require.Len(t, pending, 1)
			assert.Equal(t, 1, pending[0].Attempts,
				"the pending file must carry its attempt counter")
		}
	}

	// The file used every attempt of the default limit: it is not queued
	// again when the session is resumed.
	pending, err := database.GetPendingFiles(sessionID)
	require.NoError(t, err)
	assert.Empty(t, pending, "the file that reached the limit must not be queued again")
}

// Rule (T4b): a failed increment must be reported instead of being counted as
// a silent success.
func TestIncrementFileAttemptsReportsAMissingFile(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "missing-file.db"))
	require.NoError(t, err)
	defer database.Close()

	attempts, err := database.IncrementFileAttempts(99999)

	assert.Error(t, err, "the increment of a missing file must be reported")
	assert.Zero(t, attempts)
}

// databaseSnapshot is the state of the session files of a database, read with
// plain SQL so it does not depend on the migrations of the package.
type databaseSnapshot struct {
	hasAttempts    bool
	fileRows       int
	sessionRows    int
	sample         string
	attemptsValues []int
}

// snapshotDatabase reads the state of the session files of the database.
func snapshotDatabase(t *testing.T, path string) databaseSnapshot {
	t.Helper()

	var snapshot databaseSnapshot
	conn, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer conn.Close()

	rows, err := conn.Query("PRAGMA table_info(session_files)")
	require.NoError(t, err)
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		require.NoError(t, rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey))
		if name == "attempts" {
			snapshot.hasAttempts = true
		}
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())

	require.NoError(t, conn.QueryRow("SELECT COUNT(*) FROM session_files").Scan(&snapshot.fileRows))
	require.NoError(t, conn.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&snapshot.sessionRows))

	var id int64
	var relativePath, filename, status string
	err = conn.QueryRow("SELECT id, relative_path, filename, status FROM session_files ORDER BY id LIMIT 1").
		Scan(&id, &relativePath, &filename, &status)
	if err == nil {
		snapshot.sample = fmt.Sprintf("id=%d relative_path=%q filename=%q status=%q", id, relativePath, filename, status)
	} else {
		snapshot.sample = fmt.Sprintf("(no row: %v)", err)
	}

	if snapshot.hasAttempts {
		values, err := conn.Query("SELECT attempts FROM session_files ORDER BY id LIMIT 10")
		require.NoError(t, err)
		for values.Next() {
			var attempts int
			require.NoError(t, values.Scan(&attempts))
			snapshot.attemptsValues = append(snapshot.attemptsValues, attempts)
		}
		require.NoError(t, values.Err())
		require.NoError(t, values.Close())
	}
	return snapshot
}

// Rule (T4b): the migration must be applied on a copy of the live database of
// the application: the rows must survive it and the counter must start at
// zero.
//
// The live database is not part of the repository (git ignores it), so the
// test is skipped when it is not there. The original file is never opened for
// writing: only a copy of it is migrated.
//
// The live database can already carry the second migration when the
// application has run on this machine. That is not a state the code has to
// fix: the test then verifies that opening it keeps the rows and the counter
// instead of failing on a precondition it cannot control.
func TestMigrationAppliesOnACopyOfTheLiveDatabase(t *testing.T) {
	livePath := filepath.Join("..", "..", "roms_renamer.db")
	original, err := os.ReadFile(livePath)
	if err != nil {
		t.Skipf("the live database is not available: %v", err)
	}
	originalChecksum := sha256.Sum256(original)

	copyPath := filepath.Join(t.TempDir(), "roms_renamer.db")
	require.NoError(t, os.WriteFile(copyPath, original, 0o644))

	before := snapshotDatabase(t, copyPath)
	alreadyMigrated := before.hasAttempts
	t.Logf("BEFORE the migration: session_files=%d sessions=%d sample=%q attempts column=%v",
		before.fileRows, before.sessionRows, before.sample, before.hasAttempts)

	// The first open applies the migration.
	database, err := db.InitDB(copyPath)
	require.NoError(t, err)

	after := snapshotDatabase(t, copyPath)
	t.Logf("AFTER the migration: session_files=%d sessions=%d sample=%q attempts column=%v attempts=%v",
		after.fileRows, after.sessionRows, after.sample, after.hasAttempts, after.attemptsValues)
	assert.True(t, after.hasAttempts, "the migration must add the attempts column")
	assert.Equal(t, before.fileRows, after.fileRows, "the rows must survive the migration")
	assert.Equal(t, before.sessionRows, after.sessionRows, "the sessions must survive the migration")
	assert.Equal(t, before.sample, after.sample, "the rows must not change")
	if alreadyMigrated {
		// The counter already existed: the migration must not touch it.
		assert.Equal(t, before.attemptsValues, after.attemptsValues,
			"the counter must not change when the migration runs on an already migrated database")
	} else {
		for _, attempts := range after.attemptsValues {
			assert.Equal(t, 0, attempts, "the existing rows must start with the default counter")
		}
	}
	require.NoError(t, database.Close())

	// The second open must not fail: the migration is idempotent.
	second, err := db.InitDB(copyPath)
	require.NoError(t, err, "the migration must be idempotent")
	defer second.Close()

	afterSecond := snapshotDatabase(t, copyPath)
	t.Logf("AFTER the second open: session_files=%d sessions=%d sample=%q attempts column=%v attempts=%v",
		afterSecond.fileRows, afterSecond.sessionRows, afterSecond.sample, afterSecond.hasAttempts, afterSecond.attemptsValues)
	assert.Equal(t, after.fileRows, afterSecond.fileRows, "the rows must survive the second migration")
	assert.Equal(t, after.sample, afterSecond.sample, "the rows must not change on the second migration")
	assert.Equal(t, after.attemptsValues, afterSecond.attemptsValues,
		"the counter must not change when the migration runs again")

	// The original file was never touched.
	current, err := os.ReadFile(livePath)
	require.NoError(t, err)
	assert.Equal(t, originalChecksum, sha256.Sum256(current),
		"the live database must not be modified by the migration")
}

func TestDBCredentials(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	t.Run("Save and Get Credentials", func(t *testing.T) {
		creds := db.APICredentials{
			Provider:     "ScreenScraper",
			Username:     "user",
			Password:     "secret",
			IsActive:     true,
			SearchByHash: true,
		}
		err := database.SaveCredentials(creds)
		assert.NoError(t, err)

		saved, err := database.GetCredentials("ScreenScraper")
		assert.NoError(t, err)
		assert.Equal(t, "user", saved.Username)
		assert.Equal(t, "secret", saved.Password)
		assert.True(t, saved.IsActive)
	})
}

// TestSaveCredentialsKeepsTheStoredSecretWhenTheIncomingOneIsEmpty pins the
// data-preservation rule: saving other settings with an empty password or api
// key must NOT erase the secret that is already stored.
func TestSaveCredentialsKeepsTheStoredSecretWhenTheIncomingOneIsEmpty(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	creds := db.APICredentials{
		Provider:     "screenscraper",
		Username:     "user",
		Password:     "secret",
		APIKey:       "key-123",
		IsActive:     true,
		SearchByHash: true,
		SearchByName: true,
	}
	assert.NoError(t, database.SaveCredentials(creds))

	// The settings form sends every field; an empty secret means "unchanged".
	updated := creds
	updated.Password = ""
	updated.APIKey = ""
	updated.Username = "other-user"
	assert.NoError(t, database.SaveCredentials(updated))

	saved, err := database.GetCredentials("screenscraper")
	assert.NoError(t, err)
	assert.Equal(t, "secret", saved.Password, "the stored password must survive an empty incoming password")
	assert.Equal(t, "key-123", saved.APIKey, "the stored api key must survive an empty incoming api key")
	assert.Equal(t, "other-user", saved.Username, "the other fields must still be updated")
}
