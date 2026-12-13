package orchestrator_test

import (
	"archive/zip"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"romsRename/internal/db"
	"romsRename/internal/orchestrator"
	"romsRename/internal/renamer"
	"romsRename/internal/scraper"
	"romsRename/internal/scraper/mocks"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestOrchestratorStart(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	database, err := db.InitDB(dbPath)
	assert.NoError(t, err)
	defer database.Close()

	// Create a test file
	romRel := "mario.sfc"
	romPath := filepath.Join(tmpDir, romRel)
	content := []byte("mario rom content")
	err = os.WriteFile(romPath, content, 0644)
	assert.NoError(t, err)

	// Mock scraper
	mockScraper := mocks.NewScraper(t)
	mockScraper.On("Name").Return("MockScraper").Maybe()
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(true).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(&scraper.Metadata{
		Name:   "Super Mario World",
		Region: "USA",
	}, nil).Maybe()

	// Progress callback
	done := make(chan bool, 1)
	var maxTotal, maxProcessed int32
	progCb := func(p orchestrator.Progress) {
		if p.Total > 0 {
			maxTotal = p.Total
		}
		if p.Processed > 0 {
			maxProcessed = p.Processed
		}
		if p.Status == "completed" {
			select {
			case done <- true:
			default:
			}
		}
	}

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	o.MaxWorkers = 2

	err = o.Start(tmpDir)
	assert.NoError(t, err)

	select {
	case <-done:
		// Success
	case <-time.After(10 * time.Second):
		t.Fatal("timeout waiting for orchestrator to finish")
	}

	assert.Equal(t, int32(1), maxTotal)
	assert.Equal(t, int32(1), maxProcessed)

	// Verify DB update
	session, err := database.GetLatestSession()
	assert.NoError(t, err)
	assert.Equal(t, "completed", session.Status)
}

func TestOrchestratorNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	database, _ := db.InitDB(":memory:")
	defer database.Close()

	_ = os.WriteFile(filepath.Join(tmpDir, "unknown.sfc"), []byte("unknown"), 0644)

	mockScraper := mocks.NewScraper(t)
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(true).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(nil, nil)
	mockScraper.On("SearchByName", mock.Anything, mock.Anything).Return(nil, nil)

	done := make(chan bool, 1)
	progCb := func(p orchestrator.Progress) {
		if p.Status == "completed" {
			done <- true
		}
	}

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	_ = o.Start(tmpDir)

	<-done

	f, _ := database.GetFileByID(1)
	assert.Equal(t, "not_found", f.Status)
	// A provider that answers without finding the game is not a failure: the
	// file is not found and it does not carry any error.
	assert.False(t, f.ErrorMessage.Valid,
		"a game that no provider knows must not carry an error message")
}

func TestOrchestratorPauseResume(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_pause.db")
	database, _ := db.InitDB(dbPath)
	defer database.Close()

	mockScraper := mocks.NewScraper(t)
	mockScraper.On("Name").Return("MockScraper").Maybe()
	mockScraper.On("CanSearchByHash").Return(true).Maybe()

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, nil)
	o.MaxWorkers = 1

	o.Pause()
	o.Resume()
}

// slowScraper sleeps before answering so pause/resume/stop interleave with real work.
type slowScraper struct{ delay time.Duration }

func (s slowScraper) Name() string          { return "slow" }
func (s slowScraper) CanSearchByHash() bool { return true }
func (s slowScraper) CanSearchByName() bool { return true }
func (s slowScraper) SearchByHash(ctx context.Context, _ scraper.SearchQuery) (*scraper.Metadata, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(s.delay):
	}
	return &scraper.Metadata{Name: "Game", Region: "USA"}, nil
}
func (s slowScraper) SearchByName(ctx context.Context, q scraper.SearchQuery) (*scraper.Metadata, error) {
	return s.SearchByHash(ctx, q)
}

// TestOrchestratorConcurrentControlIsRaceFree hammers Pause/Resume/Stop while a
// run is in flight. Under -race the unguarded cancel/resumeChan fields trip the
// race detector before the orchestrator guards them.
func TestOrchestratorConcurrentControlIsRaceFree(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "race.db"))
	assert.NoError(t, err)
	defer database.Close()

	for i := 0; i < 20; i++ {
		err := os.WriteFile(filepath.Join(tmpDir, fmt.Sprintf("rom%02d.sfc", i)), []byte("content"), 0644)
		assert.NoError(t, err)
	}

	final := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final <- p.Status:
			default:
			}
		}
	}
	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{slowScraper{delay: 2 * time.Millisecond}}, progCb)
	o.MaxWorkers = 2

	startErr := make(chan error, 1)
	go func() { startErr <- o.Start(tmpDir) }()

	hammerUntil := time.Now().Add(50 * time.Millisecond)
	var hammer sync.WaitGroup
	for i := 0; i < 4; i++ {
		hammer.Add(1)
		go func() {
			defer hammer.Done()
			for time.Now().Before(hammerUntil) {
				o.Pause()
				o.Resume()
				o.Stop()
			}
		}()
	}
	hammer.Wait()

	select {
	case err := <-startErr:
		assert.NoError(t, err)
	case <-time.After(15 * time.Second):
		t.Fatal("Start did not finish after Stop hammering")
	}

	// workerLoop persists the final status before emitting the final progress.
	select {
	case <-final:
	case <-time.After(15 * time.Second):
		t.Fatal("orchestrator never reached a final status")
	}
	session, err := database.GetLatestSession()
	assert.NoError(t, err)
	assert.Contains(t, []string{"completed", "stopped"}, session.Status)
}

// Rule 2 (T4a): the whole run shares one rate limiter, so the provider calls
// of every worker are spaced by the configured rate. With two requests per
// second, N calls take at least (N-1)/2 seconds.
func TestOrchestratorThrottlesTheProviderCalls(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "throttle.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, database.SaveConfig("requests_per_second", "2"))

	const files = 4
	for i := 0; i < files; i++ {
		err = os.WriteFile(filepath.Join(tmpDir, fmt.Sprintf("rom%02d.sfc", i)), []byte("content"), 0644)
		require.NoError(t, err)
	}

	// The scraper only answers the search by hash, so every file triggers
	// exactly one provider call.
	mockScraper := mocks.NewScraper(t)
	mockScraper.On("Name").Return("MockScraper").Maybe()
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(false).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(nil, nil).Maybe()

	final := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final <- p.Status:
			default:
			}
		}
	}

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	o.MaxWorkers = 4

	start := time.Now()
	require.NoError(t, o.Start(tmpDir))

	select {
	case <-final:
	case <-time.After(30 * time.Second):
		t.Fatal("the orchestrator never reached a final status")
	}
	elapsed := time.Since(start)

	assert.GreaterOrEqual(t, elapsed, time.Duration(files-1)*500*time.Millisecond,
		"the shared limiter must space the provider calls of the whole run")
}

// Rule 2 (T4a): the requests per second are read from the configuration
// table, like the worker count.
func TestOrchestratorReadsTheRequestsPerSecondConfig(t *testing.T) {
	t.Run("missing key keeps the default", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "default.db"))
		require.NoError(t, err)
		defer database.Close()

		o := orchestrator.NewOrchestrator(database, nil, nil)
		assert.Equal(t, 4, o.RequestsPerSecond)
	})

	t.Run("configured value is honoured", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "configured.db"))
		require.NoError(t, err)
		defer database.Close()
		require.NoError(t, database.SaveConfig("requests_per_second", "7"))

		o := orchestrator.NewOrchestrator(database, nil, nil)
		assert.Equal(t, 7, o.RequestsPerSecond)
	})

	t.Run("zero means unlimited", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "unlimited.db"))
		require.NoError(t, err)
		defer database.Close()
		require.NoError(t, database.SaveConfig("requests_per_second", "0"))

		o := orchestrator.NewOrchestrator(database, nil, nil)
		assert.Equal(t, 0, o.RequestsPerSecond)
	})

	t.Run("invalid value keeps the default", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "invalid.db"))
		require.NoError(t, err)
		defer database.Close()
		require.NoError(t, database.SaveConfig("requests_per_second", "not-a-number"))

		o := orchestrator.NewOrchestrator(database, nil, nil)
		assert.Equal(t, 4, o.RequestsPerSecond)
	})
}

// Rule 2 (T4a): the limiter spaces the calls: with two requests per second,
// N calls take at least (N-1)/2 seconds.
func TestRateLimiterThrottles(t *testing.T) {
	limiter := orchestrator.NewRateLimiter(2)

	const calls = 3
	start := time.Now()
	for i := 0; i < calls; i++ {
		require.NoError(t, limiter.Wait(context.Background()))
	}
	elapsed := time.Since(start)

	assert.GreaterOrEqual(t, elapsed, time.Duration(calls-1)*500*time.Millisecond,
		"the limiter must space the calls of the whole run")
}

// Rule 2 (T4a): the wait of the limiter is cancellable, so a stopped run does
// not have to wait for the limiter.
func TestRateLimiterWaitIsCancellable(t *testing.T) {
	limiter := orchestrator.NewRateLimiter(1)
	require.NoError(t, limiter.Wait(context.Background())) // takes the only token

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	err := limiter.Wait(ctx)

	assert.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(start), 500*time.Millisecond,
		"a cancelled wait must return at once")
}

// Rule 2 (T4a): a limiter without a rate never delays the callers.
func TestRateLimiterUnlimitedDoesNotDelay(t *testing.T) {
	limiter := orchestrator.NewRateLimiter(0)

	start := time.Now()
	for i := 0; i < 10; i++ {
		require.NoError(t, limiter.Wait(context.Background()))
	}

	assert.Less(t, time.Since(start), 100*time.Millisecond,
		"an unlimited limiter must not delay the callers")
}

// Rule (T4b): every processing attempt must be counted, so a resumed session
// leaves out the files that failed too many times.
func TestOrchestratorCountsEveryProcessingAttempt(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "attempts.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "unknown.sfc"), []byte("unknown"), 0644))

	mockScraper := mocks.NewScraper(t)
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(true).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	mockScraper.On("SearchByName", mock.Anything, mock.Anything).Return(nil, nil).Maybe()

	final := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final <- p.Status:
			default:
			}
		}
	}

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	o.MaxWorkers = 1
	require.NoError(t, o.Start(tmpDir))

	select {
	case <-final:
	case <-time.After(15 * time.Second):
		t.Fatal("the orchestrator never reached a final status")
	}

	var attempts int
	require.NoError(t, database.Conn.QueryRow(`SELECT attempts FROM session_files WHERE id = 1`).Scan(&attempts))
	assert.Equal(t, 1, attempts, "the processing attempt must be counted")
}

// Rule (T4b): a file that used every attempt must not be processed again when
// the session is resumed.
func TestOrchestratorDoesNotProcessAFileThatReachedTheMaxAttempts(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "resume.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, database.SaveConfig("max_attempts", "1"))

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "unknown.sfc"), []byte("unknown"), 0644))

	mockScraper := mocks.NewScraper(t)
	mockScraper.On("Name").Return("MockScraper").Maybe()
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(true).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	mockScraper.On("SearchByName", mock.Anything, mock.Anything).Return(nil, nil).Maybe()

	final := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final <- p.Status:
			default:
			}
		}
	}

	// The first run processes the file and leaves it as not found.
	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	o.MaxWorkers = 1
	require.NoError(t, o.Start(tmpDir))
	select {
	case <-final:
	case <-time.After(15 * time.Second):
		t.Fatal("the orchestrator never reached a final status")
	}
	mockScraper.AssertNumberOfCalls(t, "SearchByHash", 1)

	// The session is resumed: the file already used the only attempt it is
	// allowed, so it must not be processed again.
	session, err := database.GetLatestSession()
	require.NoError(t, err)
	require.NoError(t, database.UpdateSessionStatus(session.ID, "stopped"))

	final2 := make(chan string, 1)
	progCb2 := func(p orchestrator.Progress) {
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final2 <- p.Status:
			default:
			}
		}
	}
	o2 := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb2)
	o2.MaxWorkers = 1
	require.NoError(t, o2.Start(tmpDir))
	select {
	case <-final2:
	case <-time.After(15 * time.Second):
		t.Fatal("the orchestrator never reached a final status")
	}

	mockScraper.AssertNumberOfCalls(t, "SearchByHash", 1)
}

// cappedProvider is a provider that reports that it reached the monthly limit
// configured for it.
type cappedProvider struct {
	hashCalls int32
	nameCalls int32
}

func (c *cappedProvider) Name() string          { return "CappedProvider" }
func (c *cappedProvider) CanSearchByHash() bool { return true }
func (c *cappedProvider) CanSearchByName() bool { return true }
func (c *cappedProvider) SearchByHash(ctx context.Context, _ scraper.SearchQuery) (*scraper.Metadata, error) {
	atomic.AddInt32(&c.hashCalls, 1)
	return nil, fmt.Errorf("%w: the monthly limit was reached", scraper.ErrQuotaLimitReached)
}
func (c *cappedProvider) SearchByName(ctx context.Context, _ scraper.SearchQuery) (*scraper.Metadata, error) {
	atomic.AddInt32(&c.nameCalls, 1)
	return nil, fmt.Errorf("%w: the monthly limit was reached", scraper.ErrQuotaLimitReached)
}

// Rule 3 (T4b): the orchestrator must skip a provider that reached its
// monthly limit and keep working with the other one.
func TestOrchestratorSkipsAProviderThatReachedItsQuotaLimit(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "skip.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "game.sfc"), []byte("rom content"), 0644))

	capped := &cappedProvider{}
	working := mocks.NewScraper(t)
	working.On("Name").Return("WorkingProvider").Maybe()
	working.On("CanSearchByHash").Return(true).Maybe()
	working.On("CanSearchByName").Return(true).Maybe()
	working.On("SearchByHash", mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	working.On("SearchByName", mock.Anything, mock.Anything).Return(nil, nil).Maybe()

	messages := make(chan string, 32)
	final := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.Message != "" {
			select {
			case messages <- p.Message:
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

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{capped, working}, progCb)
	o.MaxWorkers = 1
	require.NoError(t, o.Start(tmpDir))

	select {
	case status := <-final:
		assert.Equal(t, "completed", status, "the run must not fail when a provider reaches its limit")
	case <-time.After(15 * time.Second):
		t.Fatal("the orchestrator never reached a final status")
	}

	assert.Equal(t, int32(1), atomic.LoadInt32(&capped.hashCalls),
		"the capped provider must be called once")
	assert.Equal(t, int32(0), atomic.LoadInt32(&capped.nameCalls),
		"the capped provider must not be called again")

	// The other provider keeps working: it is asked for both searches.
	working.AssertNumberOfCalls(t, "SearchByHash", 1)
	working.AssertNumberOfCalls(t, "SearchByName", 1)

	// The file was searched but not identified: it says why it was not
	// searched everywhere.
	file, err := database.GetFileByID(1)
	require.NoError(t, err)
	assert.Equal(t, "not_found", file.Status)

	// The limit must be reported to the user.
	reported := false
	for {
		select {
		case msg := <-messages:
			if strings.Contains(strings.ToLower(msg), "límite") {
				reported = true
			}
			continue
		default:
		}
		break
	}
	assert.True(t, reported, "the monthly limit must be reported in the progress")
}

// Rule 3 (T4b): a provider that reached its monthly limit must not be called
// again, the run must keep working and the files that could not be searched
// must say so.
func TestOrchestratorStopsCallingAProviderThatReachedItsQuotaLimit(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "quota.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, database.SaveConfig("quota_limit_screenscraper", "2"))

	const files = 4
	for i := 0; i < files; i++ {
		err = os.WriteFile(filepath.Join(tmpDir, fmt.Sprintf("rom%02d.sfc", i)), []byte("content"), 0644)
		require.NoError(t, err)
	}

	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"response":{"jeu":{"noms":[{"text":"Test Game","region":"us"}]}}}`)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		Username:     "dev",
		Password:     "pass",
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	provider := scraper.NewRetryScraper(scraper.NewScreenScraperClient(creds, database), 3, time.Millisecond)

	messages := make(chan string, 64)
	final := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.Message != "" {
			select {
			case messages <- p.Message:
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

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{provider}, progCb)
	o.MaxWorkers = 1
	require.NoError(t, o.Start(tmpDir))

	select {
	case status := <-final:
		assert.Equal(t, "completed", status, "the run must not fail when a provider reaches its limit")
	case <-time.After(30 * time.Second):
		t.Fatal("the orchestrator never reached a final status")
	}

	assert.Equal(t, int32(2), atomic.LoadInt32(&requests),
		"at most the configured number of requests must reach the provider")

	// The limit must be reported to the user.
	reported := false
	for {
		select {
		case msg := <-messages:
			if strings.Contains(strings.ToLower(msg), "límite") {
				reported = true
			}
			continue
		default:
		}
		break
	}
	assert.True(t, reported, "the monthly limit must be reported in the progress")

	// The files that could not be searched must end in a state that says so.
	session, err := database.GetLatestSession()
	require.NoError(t, err)
	rows, err := database.Conn.Query(
		`SELECT status, error_message FROM session_files WHERE session_id = ? ORDER BY id`, session.ID)
	require.NoError(t, err)
	defer rows.Close()

	notFound := 0
	for rows.Next() {
		var status string
		var errorMessage sql.NullString
		require.NoError(t, rows.Scan(&status, &errorMessage))
		if status != "not_found" {
			continue
		}
		notFound++
		assert.True(t, errorMessage.Valid && strings.Contains(errorMessage.String, "límite"),
			"a file that could not be searched must explain that the limit was reached")
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, files-2, notFound, "the files that were not searched must be reported as not found")
}

// Rule 6: the name the orchestrator reports as CurrentFile is the name of the
// shared helper: the base name of the container when the rom lives inside an
// archive, the name of the file otherwise.
func TestOrchestratorReportsTheSharedDisplayName(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "display.db"))
	require.NoError(t, err)
	defer database.Close()

	// A rom that lives inside an archive.
	archivePath := filepath.Join(tmpDir, "roms", "pack.zip")
	require.NoError(t, os.MkdirAll(filepath.Dir(archivePath), 0755))
	archiveFile, err := os.Create(archivePath)
	require.NoError(t, err)
	writer := zip.NewWriter(archiveFile)
	entry, err := writer.Create("inner/game.sfc")
	require.NoError(t, err)
	_, err = entry.Write([]byte("rom content"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	require.NoError(t, archiveFile.Close())

	mockScraper := mocks.NewScraper(t)
	mockScraper.On("Name").Return("MockScraper").Maybe()
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(true).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(&scraper.Metadata{
		Name: "Super Mario World", Region: "USA",
	}, nil).Maybe()

	identified := make(chan orchestrator.Progress, 1)
	progCb := func(p orchestrator.Progress) {
		if p.ProposedName != "" {
			select {
			case identified <- p:
			default:
			}
		}
	}

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	o.MaxWorkers = 1
	require.NoError(t, o.Start(tmpDir))

	var progress orchestrator.Progress
	select {
	case progress = <-identified:
	case <-time.After(15 * time.Second):
		t.Fatal("the orchestrator never identified the rom")
	}

	file, err := database.GetFileByID(progress.ID)
	require.NoError(t, err)
	assert.Equal(t, renamer.DisplayName(*file), progress.CurrentFile,
		"the orchestrator must report the name of the shared helper")
	assert.Equal(t, "pack.zip", progress.CurrentFile,
		"the rom of an archive is identified by the base name of its container")
}

// TestOrchestratorContinuesWhenOneArchiveIsUnreadable pins the resilience rule:
// one corrupt archive must not abort the whole scan; the healthy files still
// get identified.
func TestOrchestratorContinuesWhenOneArchiveIsUnreadable(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "partial.db"))
	assert.NoError(t, err)
	defer database.Close()

	// A file that is not a valid zip but carries a rom extension.
	err = os.WriteFile(filepath.Join(tmpDir, "broken.zip"), []byte("not a real archive"), 0644)
	assert.NoError(t, err)
	err = os.WriteFile(filepath.Join(tmpDir, "good.sfc"), []byte("good rom content"), 0644)
	assert.NoError(t, err)

	mockScraper := mocks.NewScraper(t)
	mockScraper.On("Name").Return("MockScraper").Maybe()
	mockScraper.On("CanSearchByHash").Return(true).Maybe()
	mockScraper.On("CanSearchByName").Return(true).Maybe()
	mockScraper.On("SearchByHash", mock.Anything, mock.Anything).Return(&scraper.Metadata{
		Name: "Good Game", Region: "USA",
	}, nil).Maybe()

	final := make(chan string, 1)
	identified := make(chan string, 1)
	progCb := func(p orchestrator.Progress) {
		if p.ProposedName != "" {
			select {
			case identified <- p.CurrentFile:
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

	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{mockScraper}, progCb)
	o.MaxWorkers = 1

	assert.NoError(t, o.Start(tmpDir))

	select {
	case status := <-final:
		assert.Equal(t, "completed", status)
	case <-time.After(15 * time.Second):
		t.Fatal("orchestrator never reached a final status")
	}

	// The healthy rom was still identified, despite the broken archive.
	select {
	case name := <-identified:
		assert.Contains(t, name, "good.sfc")
	case <-time.After(5 * time.Second):
		t.Fatal("the healthy rom was never identified")
	}
}

// TestOrchestratorResumeDoesNotLeaveAWorkerBlocked pins the pause/resume
// liveness rule: after one pause and one resume the run must finish and every
// file must be processed. A worker that waits on a channel nobody closes would
// hang the run forever.
func TestOrchestratorResumeDoesNotLeaveAWorkerBlocked(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "resume.db"))
	assert.NoError(t, err)
	defer database.Close()

	for i := 0; i < 40; i++ {
		err := os.WriteFile(filepath.Join(tmpDir, fmt.Sprintf("rom%03d.sfc", i)), []byte("content"), 0644)
		assert.NoError(t, err)
	}

	final := make(chan string, 1)
	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{slowScraper{delay: 0}},
		func(p orchestrator.Progress) {
			if p.Status == "completed" || p.Status == "stopped" || p.Status == "error" {
				select {
				case final <- p.Status:
				default:
				}
			}
		})
	o.MaxWorkers = 4
	assert.NoError(t, o.Start(tmpDir))

	// Several pause/resume cycles, the way the interface buttons are used.
	// A worker that reads the paused state and then takes the resume channel
	// after the resume already replaced it would wait forever, so the cycles
	// are repeated to make that window observable.
	for i := 0; i < 6; i++ {
		time.Sleep(15 * time.Millisecond)
		o.Pause()
		time.Sleep(15 * time.Millisecond)
		o.Resume()
	}

	select {
	case status := <-final:
		assert.Contains(t, []string{"completed", "stopped"}, status)
	case <-time.After(15 * time.Second):
		t.Fatal("the run never finished after a pause and a resume: a worker stayed blocked on the pause")
	}

	var done int
	assert.NoError(t, database.Conn.QueryRow(`SELECT COUNT(*) FROM session_files WHERE status='found'`).Scan(&done))
	assert.Equal(t, 40, done, "every file of the session must have been processed")
}

// sessionStatus reads the status of the latest session with plain SQL, so the
// test observes what is persisted and not what the orchestrator believes.
func sessionStatus(t *testing.T, database *db.DB) string {
	t.Helper()

	var status string
	require.NoError(t, database.Conn.QueryRow(
		`SELECT status FROM sessions ORDER BY id DESC LIMIT 1`).Scan(&status))
	return status
}

// blockingProvider blocks until the test releases it, so the run is still in
// flight when the test pauses it.
type blockingProvider struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockingProvider) Name() string          { return "BlockingProvider" }
func (b *blockingProvider) CanSearchByHash() bool { return true }
func (b *blockingProvider) CanSearchByName() bool { return true }
func (b *blockingProvider) SearchByHash(ctx context.Context, _ scraper.SearchQuery) (*scraper.Metadata, error) {
	b.once.Do(func() { close(b.started) })
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-b.release:
	}
	return &scraper.Metadata{Name: "Game", Region: "USA"}, nil
}
func (b *blockingProvider) SearchByName(ctx context.Context, query scraper.SearchQuery) (*scraper.Metadata, error) {
	return b.SearchByHash(ctx, query)
}

// Rule (S7): the pause and the resume are persisted in the session of the
// run in progress: the status of the session must tell that the run is
// paused, so it can be resumed and so the interface does not report a paused
// run as a running one.
func TestPauseAndResumeArePersistedInTheSession(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "pause-status.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "game.sfc"), []byte("rom content"), 0644))

	provider := &blockingProvider{started: make(chan struct{}), release: make(chan struct{})}
	final := make(chan string, 1)
	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{provider}, func(p orchestrator.Progress) {
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final <- p.Status:
			default:
			}
		}
	})
	o.MaxWorkers = 1
	require.NoError(t, o.Start(tmpDir))

	// The run is in flight: the provider is blocked.
	select {
	case <-provider.started:
	case <-time.After(15 * time.Second):
		t.Fatal("the provider was never called")
	}

	o.Pause()
	assert.Equal(t, "paused", sessionStatus(t, database),
		"the pause must be persisted in the session of the run")

	o.Resume()
	assert.Equal(t, "running", sessionStatus(t, database),
		"the resume must be persisted in the session of the run")

	close(provider.release)
	select {
	case <-final:
	case <-time.After(15 * time.Second):
		t.Fatal("the run never finished")
	}
}

// Rule (S7): a control call without a run does not persist anything: there is
// no session to update yet.
func TestPauseWithoutARunDoesNotPersistAnything(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "pause-no-run.db"))
	require.NoError(t, err)
	defer database.Close()

	o := orchestrator.NewOrchestrator(database, nil, nil)

	o.Pause()
	o.Resume()

	var sessions int
	require.NoError(t, database.Conn.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions))
	assert.Zero(t, sessions, "no session must be created by a control call")
}

// Rule (S8): a permanent failure of the provider leaves the file in "error"
// with the reason of the failure: an unauthorized answer is not the same as a
// game that nobody knows.
func TestProviderFailureLeavesTheFileInError(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tmpDir, "provider-error.db"))
	require.NoError(t, err)
	defer database.Close()

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "game.sfc"), []byte("rom content"), 0644))

	failing := mocks.NewScraper(t)
	failing.On("Name").Return("FailingProvider").Maybe()
	failing.On("CanSearchByHash").Return(true).Maybe()
	failing.On("CanSearchByName").Return(true).Maybe()
	failing.On("SearchByHash", mock.Anything, mock.Anything).
		Return(nil, &scraper.HTTPError{Status: http.StatusUnauthorized, StatusText: "Unauthorized"}).Maybe()
	failing.On("SearchByName", mock.Anything, mock.Anything).
		Return(nil, &scraper.HTTPError{Status: http.StatusUnauthorized, StatusText: "Unauthorized"}).Maybe()

	final := make(chan string, 1)
	o := orchestrator.NewOrchestrator(database, []scraper.Scraper{failing}, func(p orchestrator.Progress) {
		if p.Status == "completed" || p.Status == "stopped" {
			select {
			case final <- p.Status:
			default:
			}
		}
	})
	o.MaxWorkers = 1
	require.NoError(t, o.Start(tmpDir))

	select {
	case <-final:
	case <-time.After(15 * time.Second):
		t.Fatal("the run never finished")
	}

	file, err := database.GetFileByID(1)
	require.NoError(t, err)
	assert.Equal(t, "error", file.Status,
		"a permanent failure of the provider must not look like a game that nobody knows")
	require.True(t, file.ErrorMessage.Valid,
		"the reason of the failure must be stored with the file")
	assert.Contains(t, file.ErrorMessage.String, "FailingProvider",
		"the reason must name the provider that failed")
	assert.Contains(t, file.ErrorMessage.String, "401",
		"the reason must carry the failure of the provider")
}
