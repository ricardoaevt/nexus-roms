package scraper_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"romsRename/internal/db"
	"romsRename/internal/scraper"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inMemoryDB = ":memory:"

// captureOutput runs fn while capturing everything the process writes to the
// standard output and to the application log.
//
// The providers report through the structured log, which reaches the standard
// logger, so the output of the standard logger is captured as well: the
// guarantee that a credential never reaches the output must cover the log of
// the provider too.
func captureOutput(t *testing.T, fn func()) string {
	t.Helper()

	originalStdout := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w

	var logOutput bytes.Buffer
	originalLogWriter := log.Writer()
	log.SetOutput(&logOutput)

	originalLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logOutput, &slog.HandlerOptions{Level: slog.LevelDebug})))

	captured := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		captured <- buf.String()
	}()

	func() {
		defer func() {
			os.Stdout = originalStdout
			slog.SetDefault(originalLogger)
			log.SetOutput(originalLogWriter)
			_ = w.Close()
		}()
		fn()
	}()

	output := <-captured
	_ = r.Close()
	return output + logOutput.String()
}

// leakyScraper is a provider whose errors embed the request URL, exactly like
// the real HTTP clients do when the transport fails.
type leakyScraper struct {
	err error
}

func (l leakyScraper) Name() string          { return "leaky" }
func (l leakyScraper) CanSearchByHash() bool { return true }
func (l leakyScraper) CanSearchByName() bool { return true }
func (l leakyScraper) SearchByHash(context.Context, scraper.SearchQuery) (*scraper.Metadata, error) {
	return nil, l.err
}
func (l leakyScraper) SearchByName(context.Context, scraper.SearchQuery) (*scraper.Metadata, error) {
	return nil, l.err
}

func TestScreenScraperClient(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	t.Run("successful search", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "nexus", r.URL.Query().Get("devid"))
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, `{"response":{"jeu":{"noms":[{"text":"Super Mario World","region":"us"}],"rom":{"romregions":"us"},"editeur":{"text":"Nintendo"}}}}`)
		}))
		defer server.Close()

		creds := &db.APICredentials{
			Username:     "nexus",
			BaseURL:      server.URL,
			SearchByHash: true,
		}
		client := scraper.NewScreenScraperClient(creds, database)

		meta, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "123"})
		assert.NoError(t, err)
		assert.NotNil(t, meta)
		assert.Equal(t, "Super Mario World", meta.Name)
	})

	t.Run("successful SearchByName", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Mario", r.URL.Query().Get("romnom"))
			assert.Equal(t, "Nexus Roms v1.2.0", r.URL.Query().Get("softname"))
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, `{"response":{"jeu":{"noms":[{"text":"Super Mario World","region":"us"}],"rom":{"romregions":"us"},"editeur":{"text":"Nintendo"}}}}`)
		}))
		defer server.Close()

		creds := &db.APICredentials{
			Username:     "nexus",
			BaseURL:      server.URL,
			SearchByName: true,
		}
		client := scraper.NewScreenScraperClient(creds, database)

		meta, err := client.SearchByName(context.Background(), scraper.SearchQuery{Filename: "Mario"})
		assert.NoError(t, err)
		assert.Equal(t, "Super Mario World", meta.Name)
	})
}

// Rule 2: the credentials of the provider must never reach the output. The
// request URL is printed, so every secret parameter has to be masked.
func TestScreenScraperMasksRequestURL(t *testing.T) {
	const devid = "super-secret-devid"
	const password = "super-secret-password"
	const ssid = "super-secret-ssid"

	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"response":{"jeu":{"noms":[{"text":"Test Game","region":"us"}]}}}`)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		Username:     devid,
		Password:     password,
		APIKey:       ssid,
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewScreenScraperClient(creds, database)

	output := captureOutput(t, func() {
		_, _ = client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})
	})

	assert.NotContains(t, output, password, "the devpassword must never be printed")
	assert.NotContains(t, output, ssid, "the ssid must never be printed")
	assert.NotContains(t, output, devid, "the devid must never be printed")
	assert.Contains(t, output, "***", "the credential parameters must be masked")
}

// Rule 2: the error returned by a failed request embeds the request URL, so it
// must not carry the credentials either.
func TestScreenScraperErrorDoesNotLeakCredentials(t *testing.T) {
	const password = "super-secret-password"

	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	// A closed server makes the request fail with a transport error that
	// embeds the full request URL.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	baseURL := server.URL
	server.Close()

	creds := &db.APICredentials{
		Username:     "dev",
		Password:     password,
		BaseURL:      baseURL,
		SearchByHash: true,
	}
	client := scraper.NewScreenScraperClient(creds, database)

	_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})

	require.Error(t, err)
	assert.NotContains(t, err.Error(), password, "the returned error must not contain the credential")
}

// Rule 2: the same applies to the TheGamesDB api key.
func TestTheGamesDBMasksRequestURL(t *testing.T) {
	const apiKey = "super-secret-apikey"

	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"data":{"games":[]}}`)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		APIKey:       apiKey,
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewTheGamesDBClient(creds, database)

	output := captureOutput(t, func() {
		_, _ = client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123", HashSHA1: "sha1-abc123"})
	})

	assert.NotContains(t, output, apiKey, "the api key must never be printed")
	assert.Contains(t, output, "***", "the credential parameters must be masked")
}

// Rule 2: the same applies to the TheGamesDB api key inside the returned error.
func TestTheGamesDBErrorDoesNotLeakCredentials(t *testing.T) {
	const apiKey = "super-secret-apikey"

	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	baseURL := server.URL
	server.Close()

	creds := &db.APICredentials{
		APIKey:       apiKey,
		BaseURL:      baseURL,
		SearchByHash: true,
	}
	client := scraper.NewTheGamesDBClient(creds, database)

	_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123", HashSHA1: "sha1-abc123"})

	require.Error(t, err)
	assert.NotContains(t, err.Error(), apiKey, "the returned error must not contain the credential")
}

// Rule 2: the retry wrapper logs the provider errors, which may embed the
// request URL: the credential must not reach the output nor the final error.
func TestRetryScraperDoesNotLogCredentials(t *testing.T) {
	const password = "super-secret-password"

	inner := leakyScraper{err: fmt.Errorf(
		`Get "https://api.example.com/jeuInfos.php?devpassword=%s": dial tcp: timeout`, password)}
	retry := scraper.NewRetryScraper(inner, 1, time.Millisecond)

	var err error
	output := captureOutput(t, func() {
		_, err = retry.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})
	})

	require.Error(t, err)
	assert.NotContains(t, output, password, "the retry log must not contain the credential")
	assert.NotContains(t, err.Error(), password, "the returned error must not contain the credential")
}

// Rule 1: a failed quota counter update must be reported instead of being
// printed and ignored.
func TestScreenScraperReportsQuotaTrackerFailure(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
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

	// A closed database makes the quota counter read fail.
	require.NoError(t, database.Close())

	meta, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})

	assert.Error(t, err, "a failed quota counter update must be reported")
	assert.Nil(t, meta)
}

// Rule 1: the same applies to the TheGamesDB quota counter.
func TestTheGamesDBReportsQuotaTrackerFailure(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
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

	require.NoError(t, database.Close())

	meta, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123", HashSHA1: "sha1-abc123"})

	assert.Error(t, err, "a failed quota counter update must be reported")
	assert.Nil(t, meta)
}

// Rule 4: TheGamesDB expects the SHA1 of the rom, not its MD5: a search with
// the MD5 never matches.
func TestTheGamesDBSearchByHashUsesTheSHA1(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "sha1-123", r.URL.Query().Get("hash"),
			"the API must receive the SHA1 of the rom")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"data":{"games":[{"game_title":"Sonic the Hedgehog","release_date":"1991-06-23"}]}}`)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		APIKey:       "key123",
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewTheGamesDBClient(creds, database)

	meta, err := client.SearchByHash(context.Background(), scraper.SearchQuery{
		HashMD5:  "md5-123",
		HashSHA1: "sha1-123",
	})

	require.NoError(t, err)
	require.NotNil(t, meta, "the search by SHA1 must find the game")
	assert.Equal(t, "Sonic the Hedgehog", meta.Name)
}

// Rule 4: the search by name is the fallback of a search by hash and must
// keep working.
func TestTheGamesDBSearchByNameStillWorks(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Sonic", r.URL.Query().Get("name"))
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"data":{"games":[{"game_title":"Sonic the Hedgehog","release_date":"1991-06-23"}]}}`)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		APIKey:       "key123",
		BaseURL:      server.URL,
		SearchByName: true,
	}
	client := scraper.NewTheGamesDBClient(creds, database)

	meta, err := client.SearchByName(context.Background(), scraper.SearchQuery{Filename: "Sonic"})

	require.NoError(t, err)
	require.NotNil(t, meta)
	assert.Equal(t, "Sonic the Hedgehog", meta.Name)
}

// Rule 1: the provider clients translate the HTTP status into a classified
// error: a permission rejection is permanent and carries no credential.
func TestScreenScraperForbiddenIsClassifiedAsPermanent(t *testing.T) {
	const password = "super-secret-password"

	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		Username:     "dev",
		Password:     password,
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewScreenScraperClient(creds, database)

	_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})

	require.Error(t, err)
	var httpErr *scraper.HTTPError
	require.ErrorAs(t, err, &httpErr, "the status of the answer must be classified")
	assert.Equal(t, http.StatusForbidden, httpErr.Status)
	assert.ErrorIs(t, err, scraper.ErrUnauthorized)
	assert.False(t, scraper.IsTransient(err), "a permission rejection must not be retried")
	assert.NotContains(t, err.Error(), password, "the returned error must not contain the credential")
}

// Rule 1: a quota rejection of TheGamesDB is classified as permanent.
func TestTheGamesDBQuotaRejectionIsClassifiedAsPermanent(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		APIKey:       "key123",
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewTheGamesDBClient(creds, database)

	_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashSHA1: "sha1-abc123"})

	require.Error(t, err)
	var httpErr *scraper.HTTPError
	require.ErrorAs(t, err, &httpErr, "the status of the answer must be classified")
	assert.Equal(t, http.StatusTooManyRequests, httpErr.Status)
	assert.ErrorIs(t, err, scraper.ErrQuotaExceeded)
	assert.False(t, scraper.IsTransient(err), "a quota rejection must not be retried")
}

// Rule 1: a server error is classified as transient, so it is retried.
func TestScreenScraperServerErrorIsTransient(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		Username:     "dev",
		Password:     "pass",
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewScreenScraperClient(creds, database)

	_, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})

	require.Error(t, err)
	var httpErr *scraper.HTTPError
	require.ErrorAs(t, err, &httpErr, "the status of the answer must be classified")
	assert.Equal(t, http.StatusInternalServerError, httpErr.Status)
	assert.True(t, scraper.IsTransient(err), "a server error must be retried")
}

// TestTheGamesDBNotFoundIsNotAFailure pins the rule that a 404 from the
// provider is an unknown game, not a failure. The orchestrator tells the two
// apart: a provider that fails leaves the file in the error state, so a 404
// that arrives as an error would report a game nobody knows as a broken
// lookup.
func TestTheGamesDBNotFoundIsNotAFailure(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		APIKey:       "key123",
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewTheGamesDBClient(creds, database)

	meta, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashSHA1: "sha1-123"})
	assert.NoError(t, err)
	assert.Nil(t, meta, "a 404 is an unknown game, not a failure")
}

func TestTheGamesDBClient(t *testing.T) {
	database, _ := db.InitDB(inMemoryDB)
	defer database.Close()

	t.Run("successful search", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "key123", r.URL.Query().Get("apikey"))
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, `{"data":{"games":[{"game_title":"Sonic the Hedgehog","release_date":"1991-06-23"}]}}`)
		}))
		defer server.Close()

		creds := &db.APICredentials{
			APIKey:       "key123",
			BaseURL:      server.URL,
			SearchByHash: true,
		}
		client := scraper.NewTheGamesDBClient(creds, database)

		meta, err := client.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "123", HashSHA1: "sha1-123"})
		assert.NoError(t, err)
		assert.NotNil(t, meta)
		assert.Equal(t, "Sonic the Hedgehog", meta.Name)
		assert.Equal(t, "1991", meta.Year)
	})

	t.Run("successful SearchByName", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Sonic", r.URL.Query().Get("name"))
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, `{"data":{"games":[{"game_title":"Sonic the Hedgehog","release_date":"1991-06-23"}]}}`)
		}))
		defer server.Close()

		creds := &db.APICredentials{
			APIKey:       "key123",
			BaseURL:      server.URL,
			SearchByName: true,
		}
		client := scraper.NewTheGamesDBClient(creds, database)

		meta, err := client.SearchByName(context.Background(), scraper.SearchQuery{Filename: "Sonic"})
		assert.NoError(t, err)
		assert.Equal(t, "Sonic the Hedgehog", meta.Name)
	})
}
