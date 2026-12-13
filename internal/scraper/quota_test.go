package scraper_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"romsRename/internal/db"
	"romsRename/internal/scraper"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readTrackerCount parses the monthly API usage counter stored in the config
// table under the given key and returns its Count field.
func readTrackerCount(t *testing.T, database *db.DB, cfgKey string) int {
	t.Helper()
	raw := database.GetConfig(cfgKey, "{}")
	var tracker struct {
		Period string `json:"Period"`
		Count  int    `json:"Count"`
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &tracker),
		"tracker storage format must remain valid JSON: %q", raw)
	return tracker.Count
}

// runConcurrentIncrements launches n goroutines (released together by a start
// barrier) that each invoke one request function.
func runConcurrentIncrements(t *testing.T, n int, request func()) {
	t.Helper()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			request()
		}()
	}
	close(start)
	wg.Wait()
}

// Rule 5: the per-provider monthly quota counter is a read-modify-write on the
// config table; N concurrent workers must produce exactly N increments.
func TestConcurrentQuotaIncrement(t *testing.T) {
	const increments = 100

	t.Run("screenscraper", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "quota_ss.db"))
		require.NoError(t, err)
		defer database.Close()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		client := scraper.NewScreenScraperClient(creds, database)

		runConcurrentIncrements(t, increments, func() {
			_, _ = client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})
		})

		assert.Equal(t, increments, readTrackerCount(t, database, "api_tracker_screenscraper"),
			"every concurrent increment must be persisted (no lost updates)")
	})

	t.Run("thegamesdb", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "quota_tgdb.db"))
		require.NoError(t, err)
		defer database.Close()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, `{"data":{"games":[]}}`)
		}))
		defer server.Close()

		creds := &db.APICredentials{
			APIKey:       "key123",
			BaseURL:      server.URL,
			SearchByHash: true,
		}
		client := scraper.NewTheGamesDBClient(creds, database)

		runConcurrentIncrements(t, increments, func() {
			_, _ = client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123", HashSHA1: "sha1-abc123"})
		})

		assert.Equal(t, increments, readTrackerCount(t, database, "api_tracker_thegamesdb"),
			"every concurrent increment must be persisted (no lost updates)")
	})
}

// Rule 3: TheGamesDB searches by SHA1 only: a query without a SHA1 must not
// send any request, so the quota of the provider is not burned.
func TestTheGamesDBDoesNotFallBackToTheMD5(t *testing.T) {
	database, err := db.InitDB(filepath.Join(t.TempDir(), "no_md5.db"))
	require.NoError(t, err)
	defer database.Close()

	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"data":{"games":[]}}`)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		APIKey:       "key123",
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewTheGamesDBClient(creds, database)

	meta, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "md5-123"})

	require.NoError(t, err)
	assert.Nil(t, meta)
	assert.Equal(t, int32(0), atomic.LoadInt32(&requests),
		"no request must be sent when the query carries no SHA1")
	assert.Equal(t, 0, readTrackerCount(t, database, "api_tracker_thegamesdb"),
		"no quota must be consumed when the query carries no SHA1")
}

// Rule 5 (T4b): a provider that reached the monthly limit configured for it
// must not be called again: at most N requests reach the provider.
func TestQuotaLimitStopsTheRequestsToTheProvider(t *testing.T) {
	t.Run("screenscraper", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "limit_ss.db"))
		require.NoError(t, err)
		defer database.Close()

		require.NoError(t, database.SaveConfig("quota_limit_screenscraper", "2"))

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
		client := scraper.NewScreenScraperClient(creds, database)

		for i := 0; i < 5; i++ {
			_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})
			if i < 2 {
				assert.NoError(t, err, "the requests below the limit must be sent")
			} else {
				assert.ErrorIs(t, err, scraper.ErrQuotaLimitReached,
					"the provider must be refused once the monthly limit is reached")
			}
		}

		assert.Equal(t, int32(2), atomic.LoadInt32(&requests),
			"at most the configured number of requests must reach the provider")
		assert.Equal(t, 2, readTrackerCount(t, database, "api_tracker_screenscraper"),
			"the refused requests must not consume the quota of the provider")
	})

	t.Run("thegamesdb", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "limit_tgdb.db"))
		require.NoError(t, err)
		defer database.Close()

		require.NoError(t, database.SaveConfig("quota_limit_thegamesdb", "1"))

		var requests int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&requests, 1)
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, `{"data":{"games":[]}}`)
		}))
		defer server.Close()

		creds := &db.APICredentials{
			APIKey:       "key123",
			BaseURL:      server.URL,
			SearchByHash: true,
		}
		client := scraper.NewTheGamesDBClient(creds, database)

		for i := 0; i < 3; i++ {
			_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{
				HashMD5: "abc123", HashSHA1: "sha1-abc123"})
			if i < 1 {
				assert.NoError(t, err, "the requests below the limit must be sent")
			} else {
				assert.ErrorIs(t, err, scraper.ErrQuotaLimitReached,
					"the provider must be refused once the monthly limit is reached")
			}
		}

		assert.Equal(t, int32(1), atomic.LoadInt32(&requests),
			"at most the configured number of requests must reach the provider")
		assert.Equal(t, 1, readTrackerCount(t, database, "api_tracker_thegamesdb"),
			"the refused requests must not consume the quota of the provider")
	})
}

// Rule 5 (T4b): the unlimited configuration keeps the historical behaviour:
// every request reaches the provider.
func TestQuotaLimitUnlimitedKeepsThePreviousBehaviour(t *testing.T) {
	t.Run("no limit configured", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "no_limit.db"))
		require.NoError(t, err)
		defer database.Close()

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
		client := scraper.NewScreenScraperClient(creds, database)

		for i := 0; i < 5; i++ {
			_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})
			assert.NoError(t, err, "every request must be sent when no limit is configured")
		}

		assert.Equal(t, int32(5), atomic.LoadInt32(&requests),
			"every request must reach the provider when no limit is configured")
	})

	t.Run("a limit of zero means unlimited", func(t *testing.T) {
		database, err := db.InitDB(filepath.Join(t.TempDir(), "zero_limit.db"))
		require.NoError(t, err)
		defer database.Close()

		require.NoError(t, database.SaveConfig("quota_limit_screenscraper", "0"))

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
		client := scraper.NewScreenScraperClient(creds, database)

		for i := 0; i < 5; i++ {
			_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})
			assert.NoError(t, err, "a limit of zero must not stop any request")
		}

		assert.Equal(t, int32(5), atomic.LoadInt32(&requests),
			"a limit of zero must not stop any request")
	})
}
