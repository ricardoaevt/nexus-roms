package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"romsRename/internal/db"
	"romsRename/internal/orchestrator"
	"romsRename/internal/renamer"
	"romsRename/internal/scraper"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App struct
type App struct {
	ctx          context.Context
	database     *db.DB
	initErr      error
	orchestrator *orchestrator.Orchestrator
	mu           sync.Mutex
	isRunning    bool
}

// dbUnavailableError returns a clear error for bound methods invoked while no
// working database is available (startup failed or never ran). It prevents nil
// dereference panics and makes the init failure observable to callers.
func (a *App) dbUnavailableError() error {
	if a.initErr != nil {
		return fmt.Errorf("database unavailable: %w", a.initErr)
	}
	return fmt.Errorf("database unavailable: not initialized")
}

// logError reports a failure that cannot be returned to the caller, for
// example from a Wails binding with a fixed signature, so the failure is
// never silent.
//
// The message and its attributes are structured: the caller passes the values
// that identify the failure (the key, the session, the file) as key-value
// pairs.
func (a *App) logError(message string, args ...any) {
	slog.Error(message, args...)
}

// failStart resets the running flag and returns the error, so a failed start
// never leaves the app stuck in the running state.
func (a *App) failStart(err error) error {
	a.mu.Lock()
	a.isRunning = false
	a.mu.Unlock()
	return err
}

// NewApp creates a new App struct
func NewApp() *App {
	return &App{}
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Inicializar DB en el directorio del usuario
	home, err := filepath.Abs(".")
	if err != nil {
		// The database path falls back to the working directory, but the
		// failure is reported.
		a.logError("could not resolve the working directory", "error", err)
	}
	dbPath := filepath.Join(home, "roms_renamer.db")

	database, err := db.InitDB(dbPath)
	if err != nil {
		// Keep the error on the App so every bound method can surface it
		// instead of panicking on a nil database.
		a.initErr = err
		slog.Error("could not initialize the database", "path", dbPath, "error", err)
		return
	}
	a.database = database
}

// SessionInfo contiene información sobre una sesión previa encontrada
type SessionInfo struct {
	Found    bool   `json:"found"`
	Status   string `json:"status"`
	RootPath string `json:"root_path"`
	// TotalFiles is the number of files of the session.
	TotalFiles int `json:"total_files"`
	// DoneFiles counts only the files that reached a successful outcome
	// (found or renamed).
	DoneFiles int `json:"done_files"`
	// FailedFiles counts the files that ended the session without a
	// successful outcome (never identified or failed). They are reported
	// apart, so a file that was never identified is never presented as done.
	FailedFiles int `json:"failed_files"`
}

// CheckPreviousSession verifica si existe una sesión previa para la ruta dada
func (a *App) CheckPreviousSession(rootPath string) SessionInfo {
	if a.database == nil {
		return SessionInfo{Found: false}
	}
	latest, err := a.database.GetLatestSession()
	if err != nil {
		// A missing session is a normal case, any other failure is reported.
		if !errors.Is(err, sql.ErrNoRows) {
			a.logError("could not read the latest session", "error", err)
		}
		return SessionInfo{Found: false}
	}
	if latest == nil {
		return SessionInfo{Found: false}
	}
	// Informar si es la misma ruta, sin importar el estado
	if latest.RootPath != rootPath {
		return SessionInfo{Found: false}
	}
	total, done, failed, err := a.database.GetSessionProgress(latest.ID)
	if err != nil {
		a.logError("could not read the progress of the session", "session", latest.ID, "error", err)
	}
	return SessionInfo{
		Found:       true,
		Status:      latest.Status,
		RootPath:    latest.RootPath,
		TotalFiles:  total,
		DoneFiles:   done,
		FailedFiles: failed,
	}
}

// providerCredentials reads the credentials of a provider. A provider that is
// not configured is not an error, but a database failure is reported to the
// caller.
func (a *App) providerCredentials(provider string) (*db.APICredentials, error) {
	creds, err := a.database.GetCredentials(provider)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s credentials: %w", provider, err)
	}
	return creds, nil
}

// StartScraping inicia el proceso de scraping.
// forceRestart=true descarta la sesión anterior y empieza desde cero.
func (a *App) StartScraping(rootPath string, forceRestart bool) error {
	if a.database == nil {
		return a.dbUnavailableError()
	}
	a.mu.Lock()
	if a.isRunning {
		// Ya hay un scraping en curso: detenerlo antes de continuar
		orch := a.orchestrator
		a.mu.Unlock()
		if orch != nil {
			orch.Stop()
		}
		a.mu.Lock()
	}
	a.isRunning = true
	a.mu.Unlock()

	// Si se pide reinicio, marcar sesión previa como completada
	if forceRestart {
		latest, err := a.database.GetLatestSession()
		switch {
		case err == nil && latest != nil && latest.RootPath == rootPath:
			if err := a.database.UpdateSessionStatus(latest.ID, "completed"); err != nil {
				a.logError("could not update the status of the session", "session", latest.ID, "error", err)
			}
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			a.logError("could not read the latest session", "error", err)
		}
	}

	var scrapers []scraper.Scraper

	// 1. ScreenScraper
	ssCreds, err := a.providerCredentials("screenscraper")
	if err != nil {
		return a.failStart(err)
	}
	if ssCreds != nil && ssCreds.IsActive {
		scrapers = append(scrapers, scraper.NewRetryScraper(scraper.NewScreenScraperClient(ssCreds, a.database), 3, 2*time.Second))
	}

	// 2. TheGamesDB
	tgdbCreds, err := a.providerCredentials("thegamesdb")
	if err != nil {
		return a.failStart(err)
	}
	if tgdbCreds != nil && tgdbCreds.IsActive {
		scrapers = append(scrapers, scraper.NewRetryScraper(scraper.NewTheGamesDBClient(tgdbCreds, a.database), 3, 2*time.Second))
	}

	if len(scrapers) == 0 {
		return a.failStart(fmt.Errorf("no hay ningun proveedor de scraping activo. Configura al menos uno en Settings"))
	}

	tmpl, err := a.database.GetConfigWithError("naming_template", "{Name} ({Region})")
	if err != nil {
		return a.failStart(fmt.Errorf("read naming template: %w", err))
	}
	workerStr, err := a.database.GetConfigWithError("worker_count", "4")
	if err != nil {
		return a.failStart(fmt.Errorf("read worker count: %w", err))
	}
	workers := 4
	if w, err := strconv.Atoi(workerStr); err != nil {
		a.logError("invalid worker count", "value", workerStr, "error", err)
	} else if w > 0 {
		workers = w
	}

	orch := orchestrator.NewOrchestrator(a.database, scrapers, func(p orchestrator.Progress) {
		runtime.EventsEmit(a.ctx, "progress", p)
		// Cuando termina (completed, stopped o error), liberar el flag
		if p.Status == "completed" || p.Status == "stopped" || p.Status == "error" {
			a.mu.Lock()
			a.isRunning = false
			a.mu.Unlock()
		}
	})
	orch.Template = tmpl
	orch.MaxWorkers = workers
	// Every access to a.orchestrator is guarded by a.mu.
	a.mu.Lock()
	a.orchestrator = orch
	a.mu.Unlock()

	if err := orch.Start(rootPath); err != nil {
		// Reset the running flag so the app does not hang in "running" forever.
		return a.failStart(err)
	}
	return nil
}

func (a *App) PauseScraping() {
	a.mu.Lock()
	orch := a.orchestrator
	a.mu.Unlock()
	if orch != nil {
		orch.Pause()
	}
}

func (a *App) ResumeScraping() {
	a.mu.Lock()
	orch := a.orchestrator
	a.mu.Unlock()
	if orch != nil {
		orch.Resume()
	}
}

func (a *App) StopScraping() {
	a.mu.Lock()
	orch := a.orchestrator
	a.mu.Unlock()
	if orch != nil {
		orch.Stop()
	}
}

func (a *App) SelectDirectory() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Seleccionar Carpeta de ROMs",
	})
}

func (a *App) SaveAPICredentials(provider, username, password, apiKey, baseURL string, searchHash, searchName, isActive bool) error {
	if a.database == nil {
		return a.dbUnavailableError()
	}
	creds := db.APICredentials{
		Provider:     provider,
		Username:     username,
		Password:     password,
		APIKey:       apiKey,
		BaseURL:      baseURL,
		IsActive:     isActive,
		SearchByHash: searchHash,
		SearchByName: searchName,
	}
	return a.database.SaveCredentials(creds)
}

func (a *App) GetAPICredentials(provider string) (*db.APICredentials, error) {
	if a.database == nil {
		return nil, a.dbUnavailableError()
	}
	return a.database.GetCredentials(provider)
}

func (a *App) SaveConfigValue(key, value string) error {
	if a.database == nil {
		return a.dbUnavailableError()
	}
	return a.database.SaveConfig(key, value)
}

func (a *App) GetConfigValue(key, defaultValue string) string {
	if a.database == nil {
		// No error return in this binding: fall back to the caller default.
		return defaultValue
	}
	value, err := a.database.GetConfigWithError(key, defaultValue)
	if err != nil {
		// The binding signature cannot change: the failure is reported through
		// the app log instead of being swallowed.
		a.logError("could not read the config", "key", key, "error", err)
	}
	return value
}

// ErrorResult describes a failure of the renaming operation.
//
// FileID is the stable identity of the row the failure belongs to (the id of
// the file in the database). It lets the frontend match the failure with the
// row of the table instead of guessing it by name. A value of 0 is the non
// file identity: the failure belongs to the operation itself (no database, no
// session) and not to any file.
type ErrorResult struct {
	FileID   int64  `json:"file_id"`
	Filename string `json:"filename"`
	Reason   string `json:"reason"`
}

// ApplyRenaming ejecuta el renombrado de los archivos seleccionados
func (a *App) ApplyRenaming(ids []int64) []ErrorResult {
	var errorsList []ErrorResult

	if a.database == nil {
		// The failure belongs to the operation, not to a file: the non file
		// identity (FileID 0) tells the frontend so.
		errorsList = append(errorsList, ErrorResult{Filename: "System", Reason: "base de datos no inicializada"})
		return errorsList
	}

	successCount := 0

	// The containers renamed during this run: the members of the same archive
	// share the container that is renamed, so the second member must not try
	// to rename a container that does not exist anymore.
	renamedContainers := make(map[string]string)

	for _, id := range ids {
		file, err := a.database.GetFileByID(id)
		if err != nil {
			// The row could not be read: the failure keeps the requested id,
			// so the frontend can still mark that row as failed.
			errorsList = append(errorsList, ErrorResult{FileID: id, Filename: fmt.Sprintf("ID: %d", id), Reason: err.Error()})
			continue
		}

		if file.Status == "renamed" {
			// The file was already renamed in a previous run: there is
			// nothing to do and nothing to report.
			continue
		}

		if file.Status != "found" && file.Status != "error" {
			// The file is not ready to be renamed. Reporting it keeps the
			// frontend from showing a file that was never renamed as done.
			errorsList = append(errorsList, ErrorResult{
				FileID:   file.ID,
				Filename: renamer.DisplayName(*file),
				Reason:   fmt.Sprintf("el archivo no está listo para renombrarse (estado: %s)", file.Status),
			})
			continue
		}

		// The name shown for the file is the same the orchestrator reports as
		// CurrentFile, so the frontend can match both.
		displayName := renamer.DisplayName(*file)

		// The session that owns the file provides the root path: the files of
		// an older session must not be renamed against the root path of the
		// latest session.
		session, err := a.database.GetSessionByID(file.SessionID)
		if err != nil {
			errorsList = append(errorsList, ErrorResult{
				FileID:   file.ID,
				Filename: displayName,
				Reason:   fmt.Sprintf("no se encontró la sesión de la fila: %v", err),
			})
			continue
		}

		// The container of the archive was already renamed by another member
		// of the same archive: this member is already handled.
		if file.ContainerPath.Valid && file.ContainerPath.String != "" {
			if newContainer, handled := renamedContainers[file.ContainerPath.String]; handled {
				for _, storeErr := range a.storeRenamedFile(file, file.RelativePath, file.Filename,
					sql.NullString{String: newContainer, Valid: true}) {
					errorsList = append(errorsList, ErrorResult{FileID: file.ID, Filename: displayName, Reason: storeErr.Error()})
				}
				successCount++
				continue
			}
		}

		result, err := renamer.RenameFileWithResult(session.RootPath, *file)
		if err != nil {
			file.Status = "error"
			file.ErrorMessage = sql.NullString{String: err.Error(), Valid: true}
			// The failure of the rename comes first: it is the reason the file
			// was not renamed.
			errorsList = append(errorsList, ErrorResult{FileID: file.ID, Filename: displayName, Reason: err.Error()})
			if dbErr := a.database.UpdateFileMetadata(*file); dbErr != nil {
				errorsList = append(errorsList, ErrorResult{FileID: file.ID, Filename: displayName, Reason: fmt.Sprintf("could not persist the rename error: %v", dbErr)})
			}
			continue
		}

		// The paths of the file are updated after the rename, so the database
		// keeps matching the disk and the row can be renamed again.
		newRelativePath := file.RelativePath
		newFilename := file.Filename
		newContainer := file.ContainerPath
		if result.ContainerPath != "" {
			// The container of the archive was renamed: the member keeps its
			// name inside it.
			newContainer = sql.NullString{String: result.ContainerPath, Valid: true}
			renamedContainers[file.ContainerPath.String] = result.ContainerPath
		} else if result.RelativePath != "" {
			newRelativePath = result.RelativePath
			newFilename = filepath.Base(result.RelativePath)
		}

		for _, storeErr := range a.storeRenamedFile(file, newRelativePath, newFilename, newContainer) {
			errorsList = append(errorsList, ErrorResult{FileID: file.ID, Filename: displayName, Reason: storeErr.Error()})
		}
		successCount++
	}

	// The outcome of the renaming is reported to the frontend through the
	// returned failures and the progress log of the interface. No modal
	// dialog is opened here: the dialog ends the whole process when the
	// frontend is not available, and an ordinary failure of a rename must
	// never take the application down.
	slog.Info("the files were renamed", "count", successCount)
	return errorsList
}

// storeRenamedFile marks a file as renamed and stores the paths it has after
// the rename. Every failure is returned so it can be reported to the caller
// instead of being swallowed.
func (a *App) storeRenamedFile(file *db.SessionFile, relativePath, filename string, container sql.NullString) []error {
	var storeErrs []error

	file.Status = "renamed"
	if err := a.database.UpdateFilePaths(file.ID, relativePath, filename, container); err != nil {
		storeErrs = append(storeErrs, fmt.Errorf("could not persist the new paths: %w", err))
	}
	if err := a.database.UpdateFileMetadata(*file); err != nil {
		storeErrs = append(storeErrs, fmt.Errorf("could not persist the rename result: %w", err))
	}
	return storeErrs
}
