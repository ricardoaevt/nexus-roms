package scraper_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"romsRename/internal/db"
	"romsRename/internal/scraper"
	"romsRename/internal/scraper/mocks"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestRetryScraperSearchByHash(t *testing.T) {
	mockInner := mocks.NewScraper(t)
	query := scraper.SearchQuery{HashMD5: "123"}
	ctx := context.Background()

	t.Run("success on first try", func(t *testing.T) {
		expectedMeta := &scraper.Metadata{Name: "Mario"}
		mockInner.On("SearchByHash", ctx, query).Return(expectedMeta, nil).Once()

		retryS := scraper.NewRetryScraper(mockInner, 3, 1*time.Millisecond)
		meta, err := retryS.SearchByHash(ctx, query)

		assert.NoError(t, err)
		assert.Equal(t, expectedMeta, meta)
		mockInner.AssertExpectations(t)
	})

	t.Run("success on second try with backoff", func(t *testing.T) {
		expectedMeta := &scraper.Metadata{Name: "Mario"}
		mockInner.On("SearchByHash", ctx, query).Return(nil, errors.New("temporary error")).Once()
		mockInner.On("SearchByHash", ctx, query).Return(expectedMeta, nil).Once()
		mockInner.On("Name").Return("Mock").Maybe()

		retryS := scraper.NewRetryScraper(mockInner, 3, 1*time.Millisecond)
		start := time.Now()
		meta, err := retryS.SearchByHash(ctx, query)
		duration := time.Since(start)

		assert.NoError(t, err)
		assert.Equal(t, expectedMeta, meta)
		assert.GreaterOrEqual(t, duration, 1*time.Millisecond)
		mockInner.AssertExpectations(t)
	})

	t.Run("fails after max retries", func(t *testing.T) {
		mockInner.On("SearchByHash", ctx, query).Return(nil, errors.New("persistent error")).Times(4)
		mockInner.On("Name").Return("Mock").Maybe()

		retryS := scraper.NewRetryScraper(mockInner, 3, 1*time.Millisecond)
		meta, err := retryS.SearchByHash(ctx, query)

		assert.Error(t, err)
		assert.Nil(t, meta)
		assert.Contains(t, err.Error(), "máximos reintentos alcanzados")
		mockInner.AssertExpectations(t)
	})

	t.Run("context cancellation", func(t *testing.T) {
		cancelCtx, cancel := context.WithCancel(ctx)
		mockInner.On("SearchByHash", cancelCtx, query).Return(nil, errors.New("error")).Once()
		mockInner.On("Name").Return("Mock").Maybe()

		retryS := scraper.NewRetryScraper(mockInner, 3, 100*time.Millisecond)

		go func() {
			time.Sleep(10 * time.Millisecond)
			cancel()
		}()

		meta, err := retryS.SearchByHash(cancelCtx, query)

		assert.Error(t, err)
		assert.True(t, errors.Is(err, context.Canceled))
		assert.Nil(t, meta)
	})
}

// Rule 1: a rejection of the provider is permanent: the retry wrapper must
// not repeat the request, so the quota of the provider is not burned.
func TestRetryScraperDoesNotRetryTheRejectedRequest(t *testing.T) {
	database, err := db.InitDB(inMemoryDB)
	require.NoError(t, err)
	defer database.Close()

	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	creds := &db.APICredentials{
		Username:     "dev",
		Password:     "pass",
		BaseURL:      server.URL,
		SearchByHash: true,
	}
	client := scraper.NewScreenScraperClient(creds, database)
	retry := scraper.NewRetryScraper(client, 3, time.Millisecond)

	_, err = retry.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "abc123"})

	require.Error(t, err)
	assert.Equal(t, int32(1), atomic.LoadInt32(&requests),
		"a permanent rejection of the provider must not be retried")
}

// Rule 1: the permanent failures of a provider (authentication, permission and
// quota rejections) must not be retried: the retry budget would only burn the
// quota of the provider.
func TestRetryScraperDoesNotRetryPermanentErrors(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		sentinel error
	}{
		{"unauthorized", http.StatusUnauthorized, scraper.ErrUnauthorized},
		{"forbidden", http.StatusForbidden, scraper.ErrUnauthorized},
		{"quota exceeded", http.StatusTooManyRequests, scraper.ErrQuotaExceeded},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockInner := mocks.NewScraper(t)
			mockInner.On("SearchByHash", mock.Anything, mock.Anything).
				Return(nil, &scraper.HTTPError{
					Status:     tc.status,
					StatusText: fmt.Sprintf("%d %s", tc.status, http.StatusText(tc.status)),
				}).Once()
			mockInner.On("Name").Return("Mock").Maybe()

			retryS := scraper.NewRetryScraper(mockInner, 3, time.Millisecond)
			meta, err := retryS.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "123"})

			require.Error(t, err)
			assert.Nil(t, meta)
			mockInner.AssertNumberOfCalls(t, "SearchByHash", 1)

			var httpErr *scraper.HTTPError
			require.ErrorAs(t, err, &httpErr, "the error must keep its classification")
			assert.Equal(t, tc.status, httpErr.Status)
			assert.ErrorIs(t, err, tc.sentinel)
			assert.False(t, scraper.IsTransient(err))
		})
	}
}

// Rule 1: a transient failure (a server error) is retried with the existing
// exponential backoff.
func TestRetryScraperRetriesTransientErrors(t *testing.T) {
	mockInner := mocks.NewScraper(t)
	expectedMeta := &scraper.Metadata{Name: "Mario"}
	mockInner.On("SearchByHash", mock.Anything, mock.Anything).
		Return(nil, &scraper.HTTPError{
			Status:     http.StatusServiceUnavailable,
			StatusText: "503 Service Unavailable",
		}).Once()
	mockInner.On("SearchByHash", mock.Anything, mock.Anything).Return(expectedMeta, nil).Once()
	mockInner.On("Name").Return("Mock").Maybe()

	retryS := scraper.NewRetryScraper(mockInner, 3, time.Millisecond)
	meta, err := retryS.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "123"})

	assert.NoError(t, err)
	assert.Equal(t, expectedMeta, meta)
	mockInner.AssertNumberOfCalls(t, "SearchByHash", 2)
}

// Rule 1: when the retry budget is exhausted the final error keeps the
// classification of the failure and the message of the exhausted budget.
func TestRetryScraperKeepsTheClassificationOfTheFinalError(t *testing.T) {
	mockInner := mocks.NewScraper(t)
	mockInner.On("SearchByHash", mock.Anything, mock.Anything).
		Return(nil, &scraper.HTTPError{
			Status:     http.StatusBadGateway,
			StatusText: "502 Bad Gateway",
		}).Times(4)
	mockInner.On("Name").Return("Mock").Maybe()

	retryS := scraper.NewRetryScraper(mockInner, 3, time.Millisecond)
	_, err := retryS.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "123"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "máximos reintentos alcanzados")
	var httpErr *scraper.HTTPError
	require.ErrorAs(t, err, &httpErr, "the error must keep its classification")
	assert.Equal(t, http.StatusBadGateway, httpErr.Status)
}

// Rule 1: the error of a permanent failure keeps its classification and never
// carries the credentials of the provider.
func TestRetryScraperKeepsThePermanentErrorMaskedAndClassified(t *testing.T) {
	const password = "super-secret-password"

	mockInner := mocks.NewScraper(t)
	mockInner.On("SearchByHash", mock.Anything, mock.Anything).
		Return(nil, &scraper.HTTPError{
			Status:     http.StatusForbidden,
			StatusText: "403 Forbidden: devpassword=" + password,
		}).Once()
	mockInner.On("Name").Return("Mock").Maybe()

	retryS := scraper.NewRetryScraper(mockInner, 3, time.Millisecond)
	_, err := retryS.SearchByHash(context.Background(), scraper.SearchQuery{HashMD5: "123"})

	require.Error(t, err)
	assert.NotContains(t, err.Error(), password, "the returned error must not contain the credential")
	var httpErr *scraper.HTTPError
	require.ErrorAs(t, err, &httpErr, "the classification must survive the masking")
	assert.Equal(t, http.StatusForbidden, httpErr.Status)
}

func TestRetryScraperMetadata(t *testing.T) {
	mockInner := mocks.NewScraper(t)
	retryS := scraper.NewRetryScraper(mockInner, 3, 1*time.Millisecond)

	mockInner.On("Name").Return("MockName")
	assert.Equal(t, "Retry(MockName)", retryS.Name())

	mockInner.On("CanSearchByHash").Return(true)
	assert.True(t, retryS.CanSearchByHash())

	mockInner.On("CanSearchByName").Return(false)
	assert.False(t, retryS.CanSearchByName())

	ctx := context.Background()
	query := scraper.SearchQuery{Filename: "Mario"}
	mockInner.On("SearchByName", ctx, query).Return(&scraper.Metadata{Name: "Mario"}, nil)
	meta, err := retryS.SearchByName(ctx, query)
	assert.NoError(t, err)
	assert.Equal(t, "Mario", meta.Name)
}
