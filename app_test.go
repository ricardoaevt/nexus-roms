package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"romsRename/internal/db"
	"romsRename/internal/orchestrator"
	"romsRename/internal/renamer"
	"romsRename/internal/scraper"
	"romsRename/internal/scraper/mocks"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// captureLog redirects the application log to a buffer for the duration of the
// test and returns the buffer so the reported failures can be inspected.
//
// The packages report through the structured log, so the default logger is
// replaced by a handler that writes to the buffer.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	originalLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(&buf)
	t.Cleanup(func() {
		slog.SetDefault(originalLogger)
		log.SetOutput(os.Stderr)
	})
	return &buf
}

// newTestApp builds an App backed by a real file database in a temp dir, with
// one active ScreenScraper credential so StartScraping reaches the orchestrator
// creation path.
func newTestApp(t *testing.T) (*App, *db.DB) {
	t.Helper()
	database, err := db.InitDB(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })

	err = database.SaveCredentials(db.APICredentials{
		Provider:     "screenscraper",
		Username:     "dev",
		Password:     "pass",
		BaseURL:      "http://127.0.0.1:1", // never contacted in these tests
		IsActive:     true,
		SearchByHash: true,
	})
	require.NoError(t, err)

	app := NewApp()
	app.ctx = context.Background()
	app.database = database
	return app, database
}

// Rule 1: GetConfigValue has a fixed Wails signature, so a failed read must be
// reported through the app log instead of being silently swallowed.
func TestGetConfigValueReportsDatabaseFailure(t *testing.T) {
	app, database := newTestApp(t)
	buf := captureLog(t)
	require.NoError(t, database.Close())

	value := app.GetConfigValue("naming_template", "{Name} ({Region})")

	assert.Equal(t, "{Name} ({Region})", value, "the caller default must still be returned")
	assert.Contains(t, buf.String(), "naming_template", "the failed read must be reported")
}

// Rule 1: a failure while reading the provider credentials must be surfaced
// instead of being masked by the generic "no active provider" message.
func TestStartScrapingSurfacesCredentialReadFailure(t *testing.T) {
	app, database := newTestApp(t)
	require.NoError(t, database.Close())

	err := app.StartScraping(t.TempDir(), false)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "database is closed", "the underlying database failure must be visible")
	assert.NotContains(t, err.Error(), "proveedor", "the generic message must not hide the real cause")
}

// Rule 1: the orchestrator must propagate a failed pending-files query instead
// of starting a run that silently processes no file.
func TestOrchestratorStartPropagatesPendingFilesFailure(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "orchestrator.db"))
	require.NoError(t, err)
	defer database.Close()

	sessionID, err := database.CreateSession(tmpDir)
	require.NoError(t, err)
	require.NoError(t, database.UpdateSessionStatus(sessionID, "running"))

	// Break the query used to load the pending files of the session.
	_, err = database.Conn.Exec("DROP TABLE session_files")
	require.NoError(t, err)

	o := orchestrator.NewOrchestrator(database, nil, nil)
	err = o.Start(tmpDir)

	assert.Error(t, err, "Start must propagate the pending-files failure")
}

// Rule 1: the orchestrator reads the naming template on creation: a failed read
// must be reported through the log.
func TestOrchestratorReportsTemplateReadFailure(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "orchestrator-template.db"))
	require.NoError(t, err)
	buf := captureLog(t)
	require.NoError(t, database.Close())

	o := orchestrator.NewOrchestrator(database, nil, nil)

	assert.NotNil(t, o)
	assert.Contains(t, buf.String(), "naming_template", "the failed template read must be reported")
}

// Rule 1: every bound method must guard against a nil database and return a
// clear error instead of panicking.
// PRESERVE: GetConfigValue keeps returning the stored value and the caller
// default for a missing key.
func TestGetConfigValueKeepsPreviousBehavior(t *testing.T) {
	app, database := newTestApp(t)

	require.NoError(t, database.SaveConfig("naming_template", "{Name}"))

	assert.Equal(t, "{Name}", app.GetConfigValue("naming_template", "{Name} ({Region})"),
		"the stored value must be returned")
	assert.Equal(t, "{Name} ({Region})", app.GetConfigValue("missing", "{Name} ({Region})"),
		"the caller default must be returned for a missing key")
}

// PRESERVE: CheckPreviousSession keeps reporting the counters of the session
// stored for the given root path.
func TestCheckPreviousSessionKeepsPreviousBehavior(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	_, err = database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "game.sfc",
		Filename:     "game.sfc",
	})
	require.NoError(t, err)

	info := app.CheckPreviousSession(rootPath)
	assert.True(t, info.Found, "the session of the root path must be reported")
	assert.Equal(t, 1, info.TotalFiles)
	assert.Equal(t, 0, info.DoneFiles)

	assert.False(t, app.CheckPreviousSession(t.TempDir()).Found,
		"a session of another root path must not be reported")
}

// Rule (T5a): the level of the application log comes from the environment, so
// the verbosity of the log can be changed without rebuilding the application.
func TestNewLoggerReadsTheLevelFromTheEnvironment(t *testing.T) {
	t.Run("the default level is info", func(t *testing.T) {
		t.Setenv(logLevelEnvVar, "")

		logger := newLogger()

		assert.True(t, logger.Enabled(context.Background(), slog.LevelInfo),
			"the info level must be enabled by default")
		assert.False(t, logger.Enabled(context.Background(), slog.LevelDebug),
			"the debug level must be disabled by default")
	})

	t.Run("the level comes from the environment", func(t *testing.T) {
		t.Setenv(logLevelEnvVar, "warn")

		logger := newLogger()

		assert.True(t, logger.Enabled(context.Background(), slog.LevelWarn),
			"the level of the environment must be honoured")
		assert.False(t, logger.Enabled(context.Background(), slog.LevelInfo),
			"the info level must be disabled when the environment asks for warn")
	})

	t.Run("an unknown level keeps the default", func(t *testing.T) {
		t.Setenv(logLevelEnvVar, "loud")

		logger := newLogger()

		assert.True(t, logger.Enabled(context.Background(), slog.LevelInfo),
			"an unknown level must not silence the log")
	})
}

// Rule (T5a): the report of a previous session must tell apart the files
// that reached a successful outcome from the files that failed: a file that
// was never identified must not be presented as done.
func TestCheckPreviousSessionReportsTheFailedFiles(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)

	identifiedID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "found.sfc",
		Filename:     "found.sfc",
	})
	require.NoError(t, err)
	_, err = database.Conn.Exec(`UPDATE session_files SET status = 'found' WHERE id = ?`, identifiedID)
	require.NoError(t, err)

	failedID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "unknown.sfc",
		Filename:     "unknown.sfc",
	})
	require.NoError(t, err)
	_, err = database.Conn.Exec(`UPDATE session_files SET status = 'not_found' WHERE id = ?`, failedID)
	require.NoError(t, err)

	info := app.CheckPreviousSession(rootPath)

	require.True(t, info.Found, "the session of the root path must be reported")
	assert.Equal(t, 2, info.TotalFiles)
	assert.Equal(t, 1, info.DoneFiles, "only the identified file must count as done")
	assert.Equal(t, 1, info.FailedFiles, "the unidentified file must be counted as failed")
}

// PRESERVE: a failed rename is still reported and the failure is still
// persisted on the file.
func TestApplyRenamingKeepsReportingFailures(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "missing.sfc",
		Filename:     "missing.sfc",
	})
	require.NoError(t, err)

	file, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	file.Status = "found"
	file.NewName = sql.NullString{String: "Renamed Game", Valid: true}
	require.NoError(t, database.UpdateFileMetadata(*file))

	results := app.ApplyRenaming([]int64{fileID})

	require.Len(t, results, 1, "the failed rename must be reported")
	assert.Equal(t, "missing.sfc", results[0].Filename)

	updated, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	assert.Equal(t, "error", updated.Status, "the failure must be persisted")
}

// addArchiveMemberFile stores a rom that lives inside an archive, the way the
// scanner stores it: the member name in the relative path and the archive in
// the container path.
func addArchiveMemberFile(t *testing.T, database *db.DB, sessionID int64, container, member string) int64 {
	t.Helper()
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:     sessionID,
		RelativePath:  member,
		Filename:      filepath.Base(member),
		ContainerPath: sql.NullString{String: container, Valid: true},
	})
	require.NoError(t, err)
	return fileID
}

// writeTestArchive creates a zip archive holding a single rom.
func writeTestArchive(t *testing.T, path, member string) {
	t.Helper()
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()

	writer := zip.NewWriter(file)
	entry, err := writer.Create(member)
	require.NoError(t, err)
	_, err = entry.Write([]byte("rom content"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
}

// Rule (T2b): a failure on a rom that lives inside an archive must be
// reported with the container base name, the same identity the orchestrator
// uses as CurrentFile. Reporting the inner member name made the frontend
// unable to match the failure with its row.
func TestApplyRenamingReportsArchiveMemberFailureWithContainerDisplayName(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID := addArchiveMemberFile(t, database, sessionID, "roms/pack.zip", "inner/game.sfc")

	file, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	file.Status = "found"
	file.NewName = sql.NullString{String: "Renamed Game", Valid: true}
	require.NoError(t, database.UpdateFileMetadata(*file))

	results := app.ApplyRenaming([]int64{fileID})

	require.Len(t, results, 1, "the failed rename must be reported")
	assert.Equal(t, "pack.zip", results[0].Filename,
		"the failure must be reported with the container base name, the identity the orchestrator uses as CurrentFile")
}

// Rule (T2b): the name reported for a failure must be exactly the name the
// orchestrator reports as CurrentFile for the same file, so both sides of the
// application agree on the identity of a row.
func TestApplyRenamingUsesTheSameDisplayNameAsTheOrchestrator(t *testing.T) {
	rootPath := t.TempDir()
	database, err := db.InitDB(filepath.Join(t.TempDir(), "identity.db"))
	require.NoError(t, err)
	defer database.Close()

	writeTestArchive(t, filepath.Join(rootPath, "pack.zip"), "inner/game.sfc")

	identified := make(chan orchestrator.Progress, 1)
	final := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.ProposedName != "" {
			select {
			case identified <- p:
			default:
			}
		}
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final <- p.Status:
			default:
			}
		}
	}

	mockScraper := mocks.NewScraper(t)
	mockScraper.On("Name").Return("MockScraper").Maybe()
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(true).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(&scraper.Metadata{
		Name: "Super Mario World", Region: "USA",
	}, nil).Maybe()
	mockScraper.On("SearchByName", mock.Anything, mock.Anything).Return(&scraper.Metadata{
		Name: "Super Mario World", Region: "USA",
	}, nil).Maybe()

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	o.MaxWorkers = 1
	require.NoError(t, o.Start(rootPath))

	var identifiedFile orchestrator.Progress
	select {
	case identifiedFile = <-identified:
	case <-time.After(15 * time.Second):
		t.Fatal("the orchestrator never identified the rom")
	}
	select {
	case <-final:
	case <-time.After(15 * time.Second):
		t.Fatal("the orchestrator never reached a final status")
	}

	// Removing the archive makes the rename of the container fail.
	require.NoError(t, os.Remove(filepath.Join(rootPath, "pack.zip")))

	app := NewApp()
	app.ctx = context.Background()
	app.database = database

	results := app.ApplyRenaming([]int64{identifiedFile.ID})

	require.Len(t, results, 1, "the failed rename must be reported")
	assert.Equal(t, identifiedFile.CurrentFile, results[0].Filename,
		"the failure must use the same display name the orchestrator reported as CurrentFile")
}

// Rule (T2b): every failure of a file must carry the stable identity of the
// row it belongs to (the id of the file in the database). Without it the
// frontend cannot match the failure with its row and marks a failed rename as
// done.
func TestApplyRenamingReportsStableFileIDForEveryFileFailure(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID := addArchiveMemberFile(t, database, sessionID, "roms/pack.zip", "inner/game.sfc")

	file, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	file.Status = "found"
	file.NewName = sql.NullString{String: "Renamed Game", Valid: true}
	require.NoError(t, database.UpdateFileMetadata(*file))

	results := app.ApplyRenaming([]int64{fileID})

	require.Len(t, results, 1, "the failed rename must be reported")
	assert.Equal(t, fileID, results[0].FileID,
		"the failure must carry the id of the row it belongs to")
	assert.NotZero(t, results[0].FileID, "the id of a file failure must not be the non file identity")
}

// Rule (T2b): a failure that cannot be attached to a row (no database, no
// session) must use the non file identity, so the frontend can tell a file
// failure from an operation failure.
func TestApplyRenamingSystemFailureHasNoFileIdentity(t *testing.T) {
	app := NewApp() // no database: the operation itself cannot run

	results := app.ApplyRenaming([]int64{1})

	require.Len(t, results, 1, "the system failure must be reported")
	assert.Equal(t, int64(0), results[0].FileID,
		"a system failure must not be attributed to a file row")
}

// Rule (T2b): a failure to persist the metadata of a file must also carry the
// identity of that row, otherwise the row would look renamed in the frontend.
func TestApplyRenamingMetadataFailureKeepsTheFileIdentity(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "missing.sfc",
		Filename:     "missing.sfc",
	})
	require.NoError(t, err)

	file, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	file.Status = "found"
	file.NewName = sql.NullString{String: "Renamed Game", Valid: true}
	require.NoError(t, database.UpdateFileMetadata(*file))

	// From now on the metadata of the file cannot be persisted.
	_, err = database.Conn.Exec(`CREATE TRIGGER block_update BEFORE UPDATE ON session_files
		BEGIN SELECT RAISE(ABORT, 'metadata blocked'); END;`)
	require.NoError(t, err)

	results := app.ApplyRenaming([]int64{fileID})

	require.Len(t, results, 2, "the rename failure and the persistence failure must both be reported")
	for _, result := range results {
		assert.Equal(t, fileID, result.FileID,
			"every failure of the file must carry the id of its row")
		assert.Equal(t, "missing.sfc", result.Filename,
			"a file outside an archive is reported with its own name")
	}
}

// Rule (T2b): a file that is not ready to be renamed must be reported with
// its identity, so the frontend does not show it as renamed.
func TestApplyRenamingReportsFileThatIsNotReadyToRename(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "pending.sfc",
		Filename:     "pending.sfc",
	})
	require.NoError(t, err)

	results := app.ApplyRenaming([]int64{fileID})

	require.Len(t, results, 1, "a file that was not renamed must be reported")
	assert.Equal(t, fileID, results[0].FileID, "the failure must carry the id of its row")
	assert.Equal(t, "pending.sfc", results[0].Filename)
}

// Rule (T2b): a file that was already renamed in a previous run must not be
// reported as a failure: it was renamed, the table already shows it as done.
func TestApplyRenamingDoesNotReportAlreadyRenamedFiles(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)

	doneID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "done.sfc",
		Filename:     "done.sfc",
	})
	require.NoError(t, err)
	done, err := database.GetFileByID(doneID)
	require.NoError(t, err)
	done.Status = "renamed"
	require.NoError(t, database.UpdateFileMetadata(*done))

	failingID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "missing.sfc",
		Filename:     "missing.sfc",
	})
	require.NoError(t, err)
	failing, err := database.GetFileByID(failingID)
	require.NoError(t, err)
	failing.Status = "found"
	failing.NewName = sql.NullString{String: "Renamed Game", Valid: true}
	require.NoError(t, database.UpdateFileMetadata(*failing))

	results := app.ApplyRenaming([]int64{doneID, failingID})

	require.Len(t, results, 1, "only the failed rename must be reported")
	assert.Equal(t, failingID, results[0].FileID,
		"an already renamed file must not be reported as a failure")
}

// writeTestArchiveWithMembers creates a zip archive holding the given roms.
func writeTestArchiveWithMembers(t *testing.T, path string, members ...string) {
	t.Helper()
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()

	writer := zip.NewWriter(file)
	for _, member := range members {
		entry, err := writer.Create(member)
		require.NoError(t, err)
		_, err = entry.Write([]byte("rom content"))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
}

// markFileAsFound stores the proposed name of a file and marks it as ready to
// be renamed, the way the orchestrator leaves it.
func markFileAsFound(t *testing.T, database *db.DB, fileID int64, newName string) {
	t.Helper()
	file, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	file.Status = "found"
	file.NewName = sql.NullString{String: newName, Valid: true}
	require.NoError(t, database.UpdateFileMetadata(*file))
}

// Rule 1: the rename of a file must use the root path of the session that
// owns it. The latest session can belong to another root path, and then the
// files of the older session would be renamed against the wrong root.
func TestApplyRenamingUsesTheRootPathOfTheOwningSession(t *testing.T) {
	app, database := newTestApp(t)

	ownRoot := t.TempDir()
	latestRoot := t.TempDir()

	// The rom only exists in the root path of the session that owns it.
	require.NoError(t, os.WriteFile(filepath.Join(ownRoot, "game.sfc"), []byte("rom content"), 0644))

	ownSessionID, err := database.CreateSession(ownRoot)
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:    ownSessionID,
		RelativePath: "game.sfc",
		Filename:     "game.sfc",
	})
	require.NoError(t, err)

	// A newer session, created for another root path.
	_, err = database.CreateSession(latestRoot)
	require.NoError(t, err)

	markFileAsFound(t, database, fileID, "Renamed Game")

	results := app.ApplyRenaming([]int64{fileID})

	assert.Empty(t, results,
		"the rename must use the root path of the session that owns the file")
	assert.FileExists(t, filepath.Join(ownRoot, "Renamed Game.sfc"),
		"the file must be renamed in the root path of its own session")
	assert.NoFileExists(t, filepath.Join(ownRoot, "game.sfc"))
}

// Rule 2: after a rename the stored paths must match the disk, so the row can
// be renamed again and the database does not drift from the files.
func TestApplyRenamingUpdatesTheStoredPathsAfterTheRename(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: filepath.Join("sub", "game.sfc"),
		Filename:     "game.sfc",
	})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(rootPath, "sub"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(rootPath, "sub", "game.sfc"), []byte("rom content"), 0644))

	markFileAsFound(t, database, fileID, "Renamed Game")

	results := app.ApplyRenaming([]int64{fileID})
	require.Empty(t, results)

	updated, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("sub", "Renamed Game.sfc"), updated.RelativePath,
		"the stored path must match the file on disk")
	assert.Equal(t, "Renamed Game.sfc", updated.Filename,
		"the stored name must match the file on disk")
}

// Rule 2: the container of an archive is the file that is renamed, so the
// stored container path must be updated with the new name.
func TestApplyRenamingUpdatesTheStoredContainerPathAfterTheRename(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(rootPath, "roms"), 0755))
	writeTestArchive(t, filepath.Join(rootPath, "roms", "pack.zip"), "inner/game.sfc")
	fileID := addArchiveMemberFile(t, database, sessionID, filepath.Join("roms", "pack.zip"), "inner/game.sfc")

	markFileAsFound(t, database, fileID, "Renamed Game")

	results := app.ApplyRenaming([]int64{fileID})
	require.Empty(t, results)
	require.FileExists(t, filepath.Join(rootPath, "roms", "Renamed Game.zip"))

	updated, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	require.True(t, updated.ContainerPath.Valid)
	assert.Equal(t, filepath.Join("roms", "Renamed Game.zip"), updated.ContainerPath.String,
		"the stored container path must match the archive on disk")
}

// Rule 2: the members of the same archive share the container that is
// renamed: the second member must not be reported as a missing source, it is
// already handled by the rename of the container.
func TestApplyRenamingHandlesTheSecondMemberOfTheSameArchive(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	writeTestArchiveWithMembers(t, filepath.Join(rootPath, "pack.zip"), "inner/game.sfc", "inner/game2.sfc")

	firstID := addArchiveMemberFile(t, database, sessionID, "pack.zip", "inner/game.sfc")
	secondID := addArchiveMemberFile(t, database, sessionID, "pack.zip", "inner/game2.sfc")
	markFileAsFound(t, database, firstID, "Renamed Game")
	markFileAsFound(t, database, secondID, "Renamed Game")

	results := app.ApplyRenaming([]int64{firstID, secondID})

	assert.Empty(t, results,
		"the second member of the same archive must not be reported as a failure")
	require.FileExists(t, filepath.Join(rootPath, "Renamed Game.zip"))

	for _, fileID := range []int64{firstID, secondID} {
		updated, err := database.GetFileByID(fileID)
		require.NoError(t, err)
		assert.Equal(t, "renamed", updated.Status,
			"the member of the renamed archive must be marked as renamed")
		require.True(t, updated.ContainerPath.Valid)
		assert.Equal(t, "Renamed Game.zip", updated.ContainerPath.String,
			"the stored container path must match the archive on disk")
	}
}

// Rule 5: a successful rename must not open a modal dialog: the dialog ends
// the whole process when the frontend is not available.
func TestApplyRenamingDoesNotEndTheProcessOnSuccess(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID, err := database.AddFile(db.SessionFile{
		SessionID:    sessionID,
		RelativePath: "game.sfc",
		Filename:     "game.sfc",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(rootPath, "game.sfc"), []byte("rom content"), 0644))

	markFileAsFound(t, database, fileID, "Renamed Game")

	// The context of the app holds no frontend: a modal dialog here would end
	// the process of the test.
	results := app.ApplyRenaming([]int64{fileID})

	assert.Empty(t, results)
	assert.FileExists(t, filepath.Join(rootPath, "Renamed Game.sfc"))
}

// Rule 6: the failure of a rename carries the name of the shared helper, so
// it can never drift apart from the name the orchestrator reports.
func TestApplyRenamingUsesTheSharedDisplayName(t *testing.T) {
	app, database := newTestApp(t)
	rootPath := t.TempDir()

	sessionID, err := database.CreateSession(rootPath)
	require.NoError(t, err)
	fileID := addArchiveMemberFile(t, database, sessionID, "roms/pack.zip", "inner/game.sfc")

	file, err := database.GetFileByID(fileID)
	require.NoError(t, err)
	file.Status = "found"
	file.NewName = sql.NullString{String: "Renamed Game", Valid: true}
	require.NoError(t, database.UpdateFileMetadata(*file))

	results := app.ApplyRenaming([]int64{fileID})

	require.Len(t, results, 1, "the failed rename must be reported")
	assert.Equal(t, renamer.DisplayName(*file), results[0].Filename,
		"the failure must carry the name of the shared helper")
}

func TestNilDatabaseBoundMethodsReturnErrors(t *testing.T) {
	app := NewApp() // database == nil: startup never ran or failed

	assert.NotPanics(t, func() {
		err := app.SaveAPICredentials("screenscraper", "u", "p", "k", "", false, false, false)
		assert.Error(t, err, "SaveAPICredentials must return an error with a nil database")

		_, err = app.GetAPICredentials("screenscraper")
		assert.Error(t, err, "GetAPICredentials must return an error with a nil database")

		err = app.SaveConfigValue("key", "value")
		assert.Error(t, err, "SaveConfigValue must return an error with a nil database")

		err = app.StartScraping("/some/path", false)
		assert.Error(t, err, "StartScraping must return an error with a nil database")
	}, "bound methods must never panic when the database is nil")

	// GetConfigValue has no error return: it must fall back to the default.
	assert.NotPanics(t, func() {
		assert.Equal(t, "fallback", app.GetConfigValue("key", "fallback"))
	}, "GetConfigValue must not panic with a nil database")

	// Pre-existing guarded behavior must be preserved.
	assert.False(t, app.CheckPreviousSession("/path").Found)
	assert.Len(t, app.ApplyRenaming([]int64{1}), 1)
}

// Rule 1: a failed DB init must be recorded and surfaced (loud failure, not a
// swallowed error leaving the app half-initialized).
func TestFailedDBInitIsRecordedAndSurfaced(t *testing.T) {
	// Make the working directory read-only so db.InitDB fails during startup.
	roDir := filepath.Join(t.TempDir(), "readonly")
	require.NoError(t, os.MkdirAll(roDir, 0o755))
	require.NoError(t, os.Chmod(roDir, 0o555))
	// LIFO cleanup: restore write permission before the TempDir is removed.
	t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) })

	wd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(roDir))
	t.Cleanup(func() { _ = os.Chdir(wd) })

	app := NewApp()
	app.startup(context.Background()) // DB init must fail: read-only cwd

	// The failure must be observable, not swallowed: bound methods return
	// clear errors instead of panicking on a nil dereference.
	assert.Error(t, app.SaveConfigValue("key", "value"))
	assert.Error(t, app.StartScraping("/some/path", false))
	assert.False(t, app.CheckPreviousSession("/path").Found)
}

// Rule 2: when orchestrator.Start returns an error, isRunning must be reset to
// false so the app does not hang in the "running" state forever.
func TestStartScrapingResetsIsRunningWhenStartFails(t *testing.T) {
	app, _ := newTestApp(t)

	// A non-existent root path makes orchestrator.Start fail (ScanDirectory).
	err := app.StartScraping(filepath.Join(t.TempDir(), "does-not-exist"), false)
	assert.Error(t, err, "StartScraping must propagate the Start error")

	app.mu.Lock()
	running := app.isRunning
	app.mu.Unlock()
	assert.False(t, running, "isRunning must be reset to false when Start fails")
}

// PRESERVE: the no-scrapers path must keep working (error + isRunning reset).
func TestStartScrapingNoScrapersPathResetsIsRunning(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "empty.db"))
	require.NoError(t, err)
	defer database.Close()

	app := NewApp()
	app.ctx = context.Background()
	app.database = database

	err = app.StartScraping("/any/path", false)
	assert.Error(t, err, "StartScraping with no active scrapers must return an error")

	app.mu.Lock()
	running := app.isRunning
	app.mu.Unlock()
	assert.False(t, running)
}

// Rule 3: a.orchestrator is written by StartScraping and read by
// PauseScraping/ResumeScraping/StopScraping; all accesses must be synchronized
// (this test only surfaces the race when run with -race).
func TestOrchestratorFieldAccessIsRaceFree(t *testing.T) {
	app, _ := newTestApp(t)

	stop := make(chan struct{})
	var wg sync.WaitGroup

	// Reader goroutines exercise the a.orchestrator read paths. Only
	// ResumeScraping is used here: PauseScraping triggers the progress callback
	// (emits a Wails event requiring a real Wails context) and StopScraping
	// reaches an unsynchronized o.cancel field inside Orchestrator.Start/Stop
	// (pre-existing race in internal/orchestrator, outside T1 scope). Both
	// methods read a.orchestrator through the same guarded snapshot pattern.
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				app.ResumeScraping()
			}
		}()
	}

	// Writer goroutines: each call uses a fresh missing path so every
	// StartScraping fails at ScanDirectory without launching workers.
	const iterations = 30
	for i := 0; i < iterations; i++ {
		missing := filepath.Join(t.TempDir(), fmt.Sprintf("missing-%d", i))
		_ = app.StartScraping(missing, false)
	}

	close(stop)
	wg.Wait()
}
