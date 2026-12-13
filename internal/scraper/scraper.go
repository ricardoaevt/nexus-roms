package scraper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"romsRename/internal/db"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sentinel errors that classify the provider failures that must never be
// retried: the credentials are wrong or the quota of the provider is
// exhausted, so repeating the request only wastes the quota.
var (
	// ErrUnauthorized classifies an authentication or permission failure
	// (HTTP 401 and 403).
	ErrUnauthorized = errors.New("scraper: unauthorized")
	// ErrQuotaExceeded classifies a quota or rate limit rejection
	// (HTTP 429).
	ErrQuotaExceeded = errors.New("scraper: quota exceeded")
	// ErrQuotaLimitReached classifies the refusal of a provider that
	// reached the monthly limit configured for it: no request is sent to
	// it, so the caller must skip the provider and report the situation.
	ErrQuotaLimitReached = errors.New("scraper: monthly quota limit reached")
)

// HTTPError is the classified error of a provider request that answered with
// an unsuccessful HTTP status. The provider clients build it instead of a
// generic error, so the caller can tell a transient failure from a permanent
// one.
type HTTPError struct {
	// Status is the HTTP status code of the answer.
	Status int
	// StatusText is the status line of the answer, for example
	// "403 Forbidden".
	StatusText string
}

// Error returns the message of the rejected request.
func (e *HTTPError) Error() string {
	message := fmt.Sprintf("HTTP %d", e.Status)
	if e.StatusText != "" {
		message += " " + e.StatusText
	}
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden:
		message += ": verify the credentials or the quota of the provider"
	case http.StatusTooManyRequests:
		message += ": the quota or the rate limit of the provider is exhausted"
	}
	return message
}

// Temporary reports whether the failure may be retried. The authentication,
// permission and quota rejections are permanent: retrying them only burns the
// quota of the provider. A timeout or a server error is transient.
func (e *HTTPError) Temporary() bool {
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
		return false
	case http.StatusRequestTimeout:
		return true
	}
	return e.Status >= 500
}

// Is makes the sentinel errors match the status of the answer, so
// errors.Is(err, ErrUnauthorized) works with the errors of the providers.
func (e *HTTPError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
	case ErrQuotaExceeded:
		return e.Status == http.StatusTooManyRequests
	}
	return false
}

// IsTransient reports whether err is a failure that may be retried: a network
// error, a timeout or a server error. The failures that the providers
// classified as permanent (authentication, permission and quota rejections)
// are not transient. An error that carries no classification keeps the
// historical behaviour and is treated as transient.
func IsTransient(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrQuotaLimitReached) {
		// The provider reached its monthly limit: another attempt would be
		// refused the same way, it would only delay the report.
		return false
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.Temporary()
	}
	return true
}

type Metadata struct {
	Name      string
	Region    string
	Languages string // ej: "En,Es"
	Year      string
	Company   string
	Developer string
	Genre     string
	Players   string
	Rating    string // nota media de la comunidad
	RomType   string // "rom", "beta", "demo", "hack", "proto"
}

type SearchQuery struct {
	Filename  string
	HashMD5   string
	HashSHA1  string
	HashCRC32 string
}

type Scraper interface {
	Name() string
	SearchByHash(ctx context.Context, query SearchQuery) (*Metadata, error)
	SearchByName(ctx context.Context, query SearchQuery) (*Metadata, error)
	CanSearchByHash() bool
	CanSearchByName() bool
}

// ProviderName returns the name of the provider behind the scraper, without
// the wrapper of the retry helper, so the messages the user reads name the
// provider and not the wrapper.
func ProviderName(s Scraper) string {
	if s == nil {
		return ""
	}
	if retry, ok := s.(*RetryScraper); ok {
		return retry.inner.Name()
	}
	return s.Name()
}

// The identifiers of the providers in the configuration table.
const (
	providerScreenscraper = "screenscraper"
	providerTheGamesDB    = "thegamesdb"
)

// quotaMu serializes the read-modify-write of the per-provider monthly API
// usage counters stored in the config table, so concurrent worker goroutines
// cannot lose increments and cannot exceed the configured monthly limit.
var quotaMu sync.Mutex

// trackerConfigKey returns the config key that holds the monthly usage
// counter of the provider.
func trackerConfigKey(provider string) string {
	return "api_tracker_" + provider
}

// limitConfigKey returns the config key that holds the monthly limit of the
// provider.
func limitConfigKey(provider string) string {
	return "quota_limit_" + provider
}

// monthlyUsage returns the number of requests the provider consumed during
// the current month.
//
// The counter of another month does not count against the limit of the
// current month: the provider starts the month with a fresh counter.
func monthlyUsage(database *db.DB, provider string) (int, error) {
	key := trackerConfigKey(provider)
	cfgValue, err := database.GetConfigWithError(key, "{}")
	if err != nil {
		return 0, fmt.Errorf("read quota counter %q: %w", key, err)
	}
	var trackerData struct {
		Period string `json:"Period"`
		Count  int    `json:"Count"`
	}
	if err := json.Unmarshal([]byte(cfgValue), &trackerData); err != nil {
		return 0, fmt.Errorf("parse quota counter %q: %w", key, err)
	}
	if trackerData.Period != time.Now().Format("2006-01") {
		return 0, nil
	}
	return trackerData.Count, nil
}

// monthlyLimit returns the monthly limit of requests configured for the
// provider.
//
// A limit of 0 (the default) means unlimited: the provider is called as many
// times as the run needs, which is the historical behaviour. An invalid value
// is reported and ignored, so a typo in the configuration does not stop the
// run.
func monthlyLimit(database *db.DB, provider string) (int, error) {
	key := limitConfigKey(provider)
	raw, err := database.GetConfigWithError(key, "0")
	if err != nil {
		return 0, fmt.Errorf("read quota limit %q: %w", key, err)
	}
	limit, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		slog.Warn("invalid quota limit", "key", key, "value", raw, "error", err)
		return 0, nil
	}
	if limit < 0 {
		slog.Warn("invalid quota limit", "key", key, "value", raw, "reason", "a negative limit is not allowed")
		return 0, nil
	}
	return limit, nil
}

// consumeQuota reserves one request of the monthly quota of the provider and
// returns the number of requests consumed during the current month.
//
// When the provider already reached the configured monthly limit, the request
// is refused with ErrQuotaLimitReached and no request is sent to the
// provider: the caller must skip it and report the situation.
func consumeQuota(database *db.DB, provider string) (int, error) {
	// The check of the limit and the increment of the counter are a single
	// operation: two workers cannot consume the last request of the month at
	// the same time.
	quotaMu.Lock()
	defer quotaMu.Unlock()

	limit, err := monthlyLimit(database, provider)
	if err != nil {
		return 0, err
	}
	used, err := monthlyUsage(database, provider)
	if err != nil {
		return 0, err
	}
	if limit > 0 && used >= limit {
		return used, fmt.Errorf("%w: the monthly limit of %d requests was reached (%d used)",
			ErrQuotaLimitReached, limit, used)
	}
	return incrementAPIUsage(database, trackerConfigKey(provider))
}

// incrementAPIUsage atomically increments the monthly API usage counter stored
// under cfgKey in the config table, keeping the existing JSON storage format.
// It returns the new count.
//
// The caller must hold quotaMu: the read and the write of the counter are a
// single operation.
func incrementAPIUsage(database *db.DB, cfgKey string) (int, error) {
	period := time.Now().Format("2006-01")
	cfgValue, err := database.GetConfigWithError(cfgKey, "{}")
	if err != nil {
		return 0, fmt.Errorf("read quota counter %q: %w", cfgKey, err)
	}
	var trackerData struct {
		Period string `json:"Period"`
		Count  int    `json:"Count"`
	}
	if err := json.Unmarshal([]byte(cfgValue), &trackerData); err != nil {
		return 0, fmt.Errorf("parse quota counter %q: %w", cfgKey, err)
	}

	if trackerData.Period != period {
		trackerData.Period = period
		trackerData.Count = 1
	} else {
		trackerData.Count++
	}
	newData, err := json.Marshal(trackerData)
	if err != nil {
		return trackerData.Count, fmt.Errorf("encode quota counter %q: %w", cfgKey, err)
	}
	if err := database.SaveConfig(cfgKey, string(newData)); err != nil {
		return trackerData.Count, fmt.Errorf("save quota counter %q: %w", cfgKey, err)
	}
	return trackerData.Count, nil
}
