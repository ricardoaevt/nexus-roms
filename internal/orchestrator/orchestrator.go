package orchestrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"romsRename/internal/db"
	"romsRename/internal/files"
	"romsRename/internal/renamer"
	"romsRename/internal/scraper"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// defaultRequestsPerSecond is the number of provider requests per second
// allowed to a run when the configuration does not say otherwise.
const defaultRequestsPerSecond = 4

type Progress struct {
	ID           int64          `json:"id,omitempty"`
	Total        int32          `json:"total"`
	Processed    int32          `json:"processed"`
	CurrentFile  string         `json:"current_file"`
	ProposedName string         `json:"proposed_name"`
	Status       string         `json:"status"`
	Message      string         `json:"message,omitempty"`
	APICounts    map[string]int `json:"api_counts,omitempty"`
}

type Orchestrator struct {
	db       *db.DB
	scrapers []scraper.Scraper

	// Control de flujo. mu guards cancel, resumeChan, sessionID and runStatus
	// against concurrent control calls (Start/Stop/Pause/Resume).
	mu         sync.Mutex
	cancel     context.CancelFunc
	resumeChan chan struct{}
	isPaused   int32 // 0 = running, 1 = paused
	// sessionID is the session of the run in progress. It is 0 when no run
	// has started: a control call without a session persists nothing.
	sessionID int64
	// runStatus is the status of the run in progress: "running", "paused" or
	// "stopped". It is empty when no run has started.
	runStatus string

	progCallback func(Progress)

	// Configuración
	Template   string
	MaxWorkers int

	// RequestsPerSecond is the maximum number of provider requests per second
	// allowed to the whole run. Every worker shares the same limiter, so the
	// rate does not grow with the number of workers. 0 means unlimited: the
	// run does not add any artificial delay.
	RequestsPerSecond int

	wg sync.WaitGroup
}

// RateLimiter is a token bucket shared by every worker of a run: a worker
// takes a token before each provider call, so the whole run never exceeds the
// configured rate.
type RateLimiter struct {
	mu       sync.Mutex
	rate     float64 // tokens generated per second
	capacity float64 // maximum number of tokens
	tokens   float64 // available tokens
	lastFill time.Time
}

// NewRateLimiter returns a limiter that allows rate requests per second. A
// rate of 0 or less means unlimited: the limiter never delays a caller.
func NewRateLimiter(rate int) *RateLimiter {
	if rate <= 0 {
		return &RateLimiter{}
	}
	return &RateLimiter{
		rate:     float64(rate),
		capacity: 1,
		tokens:   1,
		lastFill: time.Now(),
	}
}

// Wait blocks until a token is available or the context is done. It returns
// the context error when the wait is cancelled, so a stopped run does not have
// to wait for the limiter.
func (l *RateLimiter) Wait(ctx context.Context) error {
	if l == nil || l.rate <= 0 {
		return nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		l.mu.Lock()
		now := time.Now()
		// The bucket is refilled with the time elapsed since the previous
		// check: every check counts only its own slice of time, so the
		// workers never count the same period twice and the calls stay
		// spaced by at least one token.
		l.tokens += now.Sub(l.lastFill).Seconds() * l.rate
		l.lastFill = now
		if l.tokens > l.capacity {
			l.tokens = l.capacity
		}
		if l.tokens >= 1 {
			l.tokens--
			l.mu.Unlock()
			return nil
		}
		wait := time.Duration((1 - l.tokens) / l.rate * float64(time.Second))
		l.mu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// providerFailures collects the failures of the providers of a search.
//
// A provider that fails is not the same as a provider that answers without
// finding the game: the first one is an error, the second one is a plain
// miss. The failure of a provider is kept once, with its name and its
// reason, so the file can report it.
type providerFailures struct {
	failures []string
	seen     map[string]bool
}

// add records the failure of a provider.
//
// The same provider is asked by hash and by name, so only its first reason
// is kept: the file carries the reason of the failure, not one copy of it
// per search.
func (p *providerFailures) add(provider string, err error) {
	if p.seen == nil {
		p.seen = make(map[string]bool)
	}
	if p.seen[provider] {
		return
	}
	p.seen[provider] = true
	p.failures = append(p.failures, fmt.Sprintf("%s: %v", provider, err))
}

// empty reports whether every provider answered without a failure.
func (p *providerFailures) empty() bool {
	return len(p.failures) == 0
}

// message returns the reasons of the failures, ready to be stored with the
// file.
func (p *providerFailures) message() string {
	return strings.Join(p.failures, "; ")
}

// cappedProviders keeps the providers that reached their monthly quota limit
// during the run.
//
// A provider that reached its limit is skipped for the rest of the run: it is
// not called again, so the quota of the provider is not wasted.
type cappedProviders struct {
	mu     sync.Mutex
	capped map[string]bool
	// anyCapped is false while no provider reached its limit: the name of a
	// provider is only asked for when there is something to compare.
	anyCapped bool
}

func newCappedProviders() *cappedProviders {
	return &cappedProviders{capped: make(map[string]bool)}
}

// add records the provider as capped. It reports whether the provider was
// not known as capped yet, so the situation is only reported once.
func (c *cappedProviders) add(s scraper.Scraper) bool {
	name := scraper.ProviderName(s)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.capped[name] {
		return false
	}
	c.capped[name] = true
	c.anyCapped = true
	return true
}

// contains reports whether the provider already reached its limit.
func (c *cappedProviders) contains(s scraper.Scraper) bool {
	c.mu.Lock()
	capped := c.anyCapped
	c.mu.Unlock()
	if !capped {
		// No provider reached its limit yet: the name of the provider is not
		// needed to know it.
		return false
	}

	name := scraper.ProviderName(s)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.capped[name]
}

// names returns the names of the capped providers, in a stable order.
func (c *cappedProviders) names() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := make([]string, 0, len(c.capped))
	for name := range c.capped {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func NewOrchestrator(database *db.DB, scrapers []scraper.Scraper, progCb func(Progress)) *Orchestrator {
	// The constructor cannot return an error, so a failed read is reported
	// through the log instead of being silently ignored.
	template, err := database.GetConfigWithError("naming_template", "{Name} ({Region})")
	if err != nil {
		slog.Error("could not read the naming template", "config", "naming_template", "error", err)
	}

	// The requests per second are read like the worker count: a missing key
	// keeps the default and an invalid value is reported and ignored.
	requestsPerSecond := defaultRequestsPerSecond
	rawRate, err := database.GetConfigWithError("requests_per_second", strconv.Itoa(defaultRequestsPerSecond))
	if err != nil {
		slog.Error("could not read the requests per second", "config", "requests_per_second", "error", err)
	} else if parsed, convErr := strconv.Atoi(rawRate); convErr != nil {
		slog.Warn("invalid requests per second", "value", rawRate, "error", convErr)
	} else if parsed < 0 {
		slog.Warn("invalid requests per second", "value", rawRate, "reason", "a negative value is not allowed")
	} else {
		requestsPerSecond = parsed
	}

	return &Orchestrator{
		db:                database,
		scrapers:          scrapers,
		resumeChan:        make(chan struct{}),
		progCallback:      progCb,
		Template:          template,
		MaxWorkers:        1, // será sobreescrito por app.go leyendo la BD
		RequestsPerSecond: requestsPerSecond,
		wg:                sync.WaitGroup{},
	}
}

func (o *Orchestrator) getAPICounts() map[string]int {
	counts := make(map[string]int)
	providers := []string{"screenscraper", "thegamesdb"}
	for _, p := range providers {
		val, err := o.db.GetConfigWithError("api_tracker_"+p, "{}")
		if err != nil {
			slog.Error("could not read the api tracker", "provider", p, "error", err)
		}
		var data struct{ Count int }
		if err := json.Unmarshal([]byte(val), &data); err != nil {
			slog.Error("could not parse the api tracker", "provider", p, "error", err)
		}
		counts[p] = data.Count
	}
	return counts
}

// updateFileMetadata persists the metadata of a file. A failed write is
// reported: a single write error must not kill the run, but it must not be
// silent either.
func (o *Orchestrator) updateFileMetadata(f db.SessionFile) {
	if err := o.db.UpdateFileMetadata(f); err != nil {
		slog.Error("could not update the metadata of the file", "file", f.ID, "filename", f.Filename, "error", err)
	}
}

func (o *Orchestrator) Start(rootPath string) error {
	ctx, cancel := context.WithCancel(context.Background())
	o.mu.Lock()
	if o.cancel != nil {
		cancel() // a previous run on this instance is superseded
	}
	o.cancel = cancel
	o.mu.Unlock()

	// 1. Verificar si existe sesión previa incompleta para esta ruta
	latest, err := o.db.GetLatestSession()
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read latest session: %w", err)
	}
	var sessionID int64

	if latest != nil && latest.RootPath == rootPath && (latest.Status == "running" || latest.Status == "paused" || latest.Status == "stopped") {
		sessionID = latest.ID
		if err := o.db.UpdateSessionStatus(sessionID, "running"); err != nil {
			return fmt.Errorf("update status of session %d: %w", sessionID, err)
		}
	} else {
		// Crear nueva sesión
		sessionID, err = o.db.CreateSession(rootPath)
		if err != nil {
			return err
		}

		// Escanear archivos (solo si es nueva sesión)
		scanned, err := files.ScanDirectory(rootPath)
		if err != nil {
			// A single unreadable archive must not abort the whole session:
			// report it and keep the files that were scanned successfully.
			slog.Error("the scan reported problems", "root", rootPath, "error", err)
			if len(scanned) == 0 {
				return fmt.Errorf("scan directory %q: %w", rootPath, err)
			}
		}

		for _, f := range scanned {
			_, err := o.db.AddFile(db.SessionFile{
				SessionID:     sessionID,
				RelativePath:  f.RelativePath,
				Filename:      f.Filename,
				ContainerPath: sql.NullString{String: f.ContainerPath, Valid: f.ContainerPath != ""},
			})
			if err != nil {
				return err
			}
		}
	}

	// 2. Obtener total real
	pending, err := o.db.GetPendingFiles(sessionID)
	if err != nil {
		return fmt.Errorf("load pending files of session %d: %w", sessionID, err)
	}

	// 3. Iniciar trabajadores
	// La sesión de la ejecución se guarda en el orquestador: la pausa y la
	// reanudación tienen que persistir su estado en ella.
	o.startRun(sessionID)

	go o.workerLoop(ctx, sessionID, int32(len(pending)), rootPath)

	return nil
}

// startRun remembers the session and the status of the run in progress.
func (o *Orchestrator) startRun(sessionID int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sessionID = sessionID
	o.runStatus = "running"
}

// setRunStatus changes the status of the run and persists it in the session.
//
// The status is changed and written under the lock that orders the control
// calls, so the persisted status is always the last requested one: a pause
// that arrives after a stop does not leave the session looking like a paused
// run.
//
// A run that is stopped does not change its status again: it is over. A
// failure is reported in the log instead of being swallowed, but it never
// aborts the control call that asked for it. When no run has started there is
// no session to update, so nothing is persisted.
func (o *Orchestrator) setRunStatus(status string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.runStatus == "stopped" && status != "stopped" {
		return
	}
	o.runStatus = status
	if o.sessionID == 0 {
		return
	}
	if err := o.db.UpdateSessionStatus(o.sessionID, status); err != nil {
		slog.Error("could not update the status of the session", "session", o.sessionID, "status", status, "error", err)
	}
}

// finishRun writes the final status of a finished run and forgets its
// session.
//
// The write happens under the lock that orders the control calls, so a
// control call that arrives at the same time cannot leave the session with a
// status that does not match the run. The session is only forgotten when it
// is still the one of the run that finished: a run that was superseded keeps
// its own session.
func (o *Orchestrator) finishRun(sessionID int64, status string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.sessionID == sessionID {
		o.runStatus = status
		o.sessionID = 0
	}
	if err := o.db.UpdateSessionStatus(sessionID, status); err != nil {
		slog.Error("could not update the status of the session", "session", sessionID, "status", status, "error", err)
	}
}

func (o *Orchestrator) workerLoop(ctx context.Context, sessionID int64, total int32, rootPath string) {
	pending, err := o.db.GetPendingFiles(sessionID)
	if err != nil {
		// The run cannot continue: the failure is reported instead of leaving
		// the session silently stuck in the running state.
		slog.Error("could not load the pending files of the session", "session", sessionID, "error", err)
		// The run is over: the session is marked as failed and a control
		// call must not change its status.
		o.finishRun(sessionID, "error")
		if o.progCallback != nil {
			o.progCallback(Progress{
				Status:  "error",
				Message: fmt.Sprintf("Cannot load the pending files of the session: %v", err),
			})
		}
		return
	}

	var processed int32
	fileChan := make(chan db.SessionFile, len(pending))
	for _, f := range pending {
		fileChan <- f
	}
	close(fileChan)

	numWorkers := o.MaxWorkers
	if numWorkers <= 0 {
		numWorkers = 1 // mínimo seguro si la BD devuelve un valor inválido
	}
	o.wg.Add(numWorkers)

	// One limiter for the whole run: every worker shares it, so the rate of
	// the provider requests does not grow with the number of workers.
	limiter := NewRateLimiter(o.RequestsPerSecond)

	// The providers that reach their monthly limit during the run are shared
	// by every worker, so a provider is not called again once it is capped.
	capped := newCappedProviders()

	for i := 0; i < numWorkers; i++ {
		go o.runWorker(ctx, limiter, capped, fileChan, &processed, total, rootPath)
	}

	o.wg.Wait()
	status := "completed"
	if ctx.Err() != nil {
		status = "stopped"
	}
	// The session of the run is forgotten: a control call that arrives now
	// must not change the status of a session that is already over.
	o.finishRun(sessionID, status)

	if o.progCallback != nil {
		o.progCallback(Progress{Status: status, APICounts: o.getAPICounts()})
	}
}

func (o *Orchestrator) runWorker(ctx context.Context, limiter *RateLimiter, capped *cappedProviders, fileChan <-chan db.SessionFile, processed *int32, total int32, rootPath string) {
	defer o.wg.Done()
	for f := range fileChan {
		// Wait for the resume. The pause state is re-read while the mutex is
		// held: a resume that happens between the check above and the lock
		// would otherwise leave this worker waiting on a fresh channel that
		// nobody closes.
		for {
			if atomic.LoadInt32(&o.isPaused) == 0 {
				break
			}
			select {
			case <-ctx.Done():
				return
			default:
			}
			o.mu.Lock()
			ch := o.resumeChan
			stillPaused := atomic.LoadInt32(&o.isPaused) == 1
			o.mu.Unlock()
			if !stillPaused {
				break
			}
			select {
			case <-ch:
			case <-ctx.Done():
				return
			}
		}

		select {
		case <-ctx.Done():
			return
		default:
			o.processFile(ctx, limiter, capped, f, rootPath, processed, total)
		}
	}
}

func (o *Orchestrator) processFile(ctx context.Context, limiter *RateLimiter, capped *cappedProviders, f db.SessionFile, rootPath string, processed *int32, total int32) {
	// Every processing attempt is counted: the counter of the file decides
	// whether a resumed session queues it again, so a file that fails is not
	// processed forever.
	attempts, attemptsErr := o.db.IncrementFileAttempts(f.ID)
	if attemptsErr != nil {
		// The counter could not be read: the attempt is still processed, but
		// the failure is reported instead of being swallowed.
		slog.Error("could not increment the attempts of the file", "file", f.ID, "filename", f.Filename, "error", attemptsErr)
	} else {
		f.Attempts = attempts
	}

	f.Status = "hashing"
	o.updateFileMetadata(f)

	var hashes *files.FileHashes
	var err error

	// Find displaying name (container if exists, otherwise filename)
	displayName := renamer.DisplayName(f)

	fullPath := filepath.Join(rootPath, f.RelativePath)
	if f.ContainerPath.Valid {
		fullPath = filepath.Join(rootPath, f.ContainerPath.String)
		if o.progCallback != nil {
			o.progCallback(Progress{Total: total, Processed: atomic.LoadInt32(processed), CurrentFile: displayName, Status: "running", Message: "Hashing internal: " + f.RelativePath, APICounts: o.getAPICounts()})
		}
		hashes, err = files.HashCompressedFile(fullPath, f.RelativePath)
	} else {
		if o.progCallback != nil {
			o.progCallback(Progress{Total: total, Processed: atomic.LoadInt32(processed), CurrentFile: displayName, Status: "running", Message: "Hashing file...", APICounts: o.getAPICounts()})
		}
		hashes, err = files.HashFile(fullPath)
	}

	if err != nil {
		f.Status = "error"
		f.ErrorMessage = sql.NullString{String: err.Error(), Valid: true}
		o.updateFileMetadata(f)
		return
	}

	f.HashMD5 = sql.NullString{String: hashes.MD5, Valid: true}
	f.HashSHA1 = sql.NullString{String: hashes.SHA1, Valid: true}
	f.HashCRC32 = sql.NullString{String: hashes.CRC32, Valid: true}
	f.Status = "scraping"
	o.updateFileMetadata(f)

	// Scraping
	if o.progCallback != nil {
		o.progCallback(Progress{Total: total, Processed: atomic.LoadInt32(processed), CurrentFile: displayName, Status: "running", Message: "Searching in APIs...", APICounts: o.getAPICounts()})
	}

	query := scraper.SearchQuery{
		Filename:  f.Filename,
		HashMD5:   hashes.MD5,
		HashSHA1:  hashes.SHA1,
		HashCRC32: hashes.CRC32,
	}

	// The failures of the providers are collected: a file that could not be
	// searched well is not a file that nobody knows.
	var failures providerFailures

	for _, s := range o.scrapers {
		if !s.CanSearchByHash() {
			continue
		}
		// A provider that reached its monthly limit is not called again.
		if capped.contains(s) {
			continue
		}

		// The limiter is shared by every worker of the run: the whole run
		// respects the configured requests per second.
		if err := limiter.Wait(ctx); err != nil {
			return
		}

		meta, err := s.SearchByHash(ctx, query)
		if err != nil {
			if errors.Is(err, scraper.ErrQuotaLimitReached) {
				// The provider reached its monthly limit: it is skipped for
				// the rest of the run and the situation is reported.
				if capped.add(s) {
					o.reportQuotaLimit(scraper.ProviderName(s), f, displayName, processed, total)
				}
				continue
			}
			// The provider failure is reported and its reason is kept with
			// the file: a permanent failure is not a game that nobody knows.
			slog.Error("the hash search failed", "provider", s.Name(), "file", displayName, "error", err)
			failures.add(scraper.ProviderName(s), err)
			continue
		}
		if meta != nil {
			o.applyMetadata(&f, meta, hashes.MD5, processed, total, s.Name())
			return
		}
	}

	// Fallback a nombre si no se encontró por hash
	for _, s := range o.scrapers {
		if !s.CanSearchByName() {
			continue
		}
		// A provider that reached its monthly limit is not called again.
		if capped.contains(s) {
			continue
		}

		// The limiter is shared by every worker of the run: the whole run
		// respects the configured requests per second.
		if err := limiter.Wait(ctx); err != nil {
			return
		}

		meta, err := s.SearchByName(ctx, query)
		if err != nil {
			if errors.Is(err, scraper.ErrQuotaLimitReached) {
				// The provider reached its monthly limit: it is skipped for
				// the rest of the run and the situation is reported.
				if capped.add(s) {
					o.reportQuotaLimit(scraper.ProviderName(s), f, displayName, processed, total)
				}
				continue
			}
			// The provider failure is reported and its reason is kept with
			// the file: a permanent failure is not a game that nobody knows.
			slog.Error("the name search failed", "provider", s.Name(), "file", displayName, "error", err)
			failures.add(scraper.ProviderName(s), err)
			continue
		}
		if meta != nil {
			o.applyMetadata(&f, meta, hashes.MD5, processed, total, s.Name())
			return
		}
	}

	if !failures.empty() {
		// No provider could identify the file and at least one of them
		// failed: the file ends in error with the reason of the failure, so
		// it is not mistaken for a game that nobody knows.
		f.Status = "error"
		f.ErrorMessage = sql.NullString{
			String: fmt.Sprintf("no se pudo buscar en %s", failures.message()),
			Valid:  true,
		}
	} else {
		f.Status = "not_found"
		// The file could not be searched in every provider: when one of them
		// reached its monthly limit, the reason is stored with the file so the
		// situation is observable and not silently reported as a plain miss.
		if names := capped.names(); len(names) > 0 {
			f.ErrorMessage = sql.NullString{
				String: fmt.Sprintf("no se pudo buscar en %s: se alcanzó el límite mensual de peticiones configurado",
					strings.Join(names, ", ")),
				Valid: true,
			}
		}
	}
	o.updateFileMetadata(f)

	p := atomic.AddInt32(processed, 1)
	if o.progCallback != nil {
		o.progCallback(Progress{
			ID:          f.ID,
			Total:       total,
			Processed:   p,
			CurrentFile: displayName,
			Status:      "running",
			APICounts:   o.getAPICounts(),
		})
	}
}

// reportQuotaLimit reports that a provider reached its monthly quota limit.
//
// The situation is visible in the log and in the progress the user reads: the
// provider is skipped for the rest of the run, so the user must know that the
// files left as not found were not searched everywhere.
func (o *Orchestrator) reportQuotaLimit(provider string, f db.SessionFile, displayName string, processed *int32, total int32) {
	slog.Warn("the provider reached its monthly quota limit and is skipped for the rest of the run", "provider", provider)
	if o.progCallback != nil {
		o.progCallback(Progress{
			ID:          f.ID,
			Total:       total,
			Processed:   atomic.LoadInt32(processed),
			CurrentFile: displayName,
			Status:      "running",
			Message: fmt.Sprintf("Límite mensual de peticiones alcanzado en %s: se omite el proveedor para el resto de la ejecución",
				provider),
			APICounts: o.getAPICounts(),
		})
	}
}

func (o *Orchestrator) applyMetadata(f *db.SessionFile, meta *scraper.Metadata, md5 string, processed *int32, total int32, provider string) {
	f.NameMetadata = sql.NullString{String: meta.Name, Valid: true}
	f.RegionMetadata = sql.NullString{String: meta.Region, Valid: true}
	f.YearMetadata = sql.NullString{String: meta.Year, Valid: true}
	f.CompanyMetadata = sql.NullString{String: meta.Company, Valid: true}
	f.Status = "found"

	// Generar nuevo nombre basado en plantilla dinámica
	// The original name is the fallback of the template: it is used when no
	// usable name can be built from the metadata.
	newName := renamer.FormatName(o.Template, renamer.TemplateData{
		Name:         meta.Name,
		Region:       meta.Region,
		Languages:    meta.Languages,
		Year:         meta.Year,
		Company:      meta.Company,
		Developer:    meta.Developer,
		Genre:        meta.Genre,
		Players:      meta.Players,
		Rating:       meta.Rating,
		RomType:      meta.RomType,
		Hash:         md5,
		OriginalName: renamer.OriginalName(*f),
	})
	f.NewName = sql.NullString{String: newName, Valid: true}

	o.updateFileMetadata(*f)

	// Find displaying name and extension
	displayName := renamer.DisplayName(*f)
	var ext string
	if f.ContainerPath.Valid {
		ext = filepath.Ext(f.ContainerPath.String)
	} else {
		ext = filepath.Ext(f.RelativePath)
	}

	p := atomic.AddInt32(processed, 1)
	if o.progCallback != nil {
		o.progCallback(Progress{
			ID:           f.ID,
			Total:        total,
			Processed:    p,
			CurrentFile:  displayName,
			ProposedName: newName + ext,
			Status:       "running",
			Message:      "Identified by " + provider,
			APICounts:    o.getAPICounts(),
		})
	}
}

func (o *Orchestrator) Pause() {
	if atomic.CompareAndSwapInt32(&o.isPaused, 0, 1) {
		// The pause is persisted in the session of the run: the state of the
		// session must tell that the run is paused, so it can be resumed and
		// so it is not reported as a running session.
		o.setRunStatus("paused")
		if o.progCallback != nil {
			o.progCallback(Progress{Status: "paused"})
		}
	}
}

func (o *Orchestrator) Resume() {
	if atomic.CompareAndSwapInt32(&o.isPaused, 1, 0) {
		o.mu.Lock()
		ch := o.resumeChan
		o.resumeChan = make(chan struct{})
		// Closed while the mutex is held: a worker that already took the old
		// channel wakes up at once, and a worker that takes the new one sees
		// the pause already lifted.
		close(ch)
		o.mu.Unlock()
		// The resume is persisted in the session of the run: the run is back
		// in course.
		o.setRunStatus("running")
		if o.progCallback != nil {
			o.progCallback(Progress{Status: "running"})
		}
	}
}

func (o *Orchestrator) Stop() {
	o.mu.Lock()
	cancel := o.cancel
	o.mu.Unlock()
	if cancel != nil {
		cancel()
		// The session is marked as stopped before the workers are released:
		// the resume that unblocks them must not leave the session as
		// "running".
		o.setRunStatus("stopped")
		o.Resume() // Asegurar que los trabajadores salgan de la pausa
	}
}
