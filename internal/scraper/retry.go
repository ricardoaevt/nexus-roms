package scraper

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// secretMask replaces the value of every credential parameter.
const secretMask = "***"

// secretQueryParams lists the query-string parameters that carry a credential.
// Their values must never reach the output, an error message or the database.
var secretQueryParams = []string{"devpassword", "devid", "ssid", "apikey", "api_key", "password"}

// maskQueryParam replaces the value of every occurrence of param in text with
// the secret mask, leaving the rest of the text untouched.
func maskQueryParam(text string, param string) string {
	needle := param + "="
	var masked strings.Builder
	for {
		idx := strings.Index(text, needle)
		if idx < 0 {
			masked.WriteString(text)
			return masked.String()
		}
		valueStart := idx + len(needle)
		masked.WriteString(text[:valueStart])
		rest := text[valueStart:]
		// The value ends at the next parameter separator, quote or space.
		end := strings.IndexAny(rest, "&\"' \t\r\n")
		if end < 0 {
			end = len(rest)
		}
		masked.WriteString(secretMask)
		text = rest[end:]
	}
}

// maskSecrets masks the value of every credential parameter found in text.
func maskSecrets(text string) string {
	for _, param := range secretQueryParams {
		text = maskQueryParam(text, param)
	}
	return text
}

// sanitizedError exposes a credential-free message while keeping the original
// error in the chain, so errors.Is and errors.As keep working.
type sanitizedError struct {
	msg string
	err error
}

func (e *sanitizedError) Error() string { return e.msg }
func (e *sanitizedError) Unwrap() error { return e.err }

// sanitizeError returns an error whose message has every credential masked.
// The returned error keeps the original one in its chain.
func sanitizeError(err error) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	masked := maskSecrets(message)
	if masked == message {
		return err
	}
	return &sanitizedError{msg: masked, err: err}
}

type RetryScraper struct {
	inner      Scraper
	maxRetries int
	baseDelay  time.Duration
}

func NewRetryScraper(inner Scraper, maxRetries int, baseDelay time.Duration) *RetryScraper {
	return &RetryScraper{
		inner:      inner,
		maxRetries: maxRetries,
		baseDelay:  baseDelay,
	}
}

func (r *RetryScraper) Name() string {
	return fmt.Sprintf("Retry(%s)", r.inner.Name())
}

func (r *RetryScraper) CanSearchByHash() bool {
	return r.inner.CanSearchByHash()
}

func (r *RetryScraper) CanSearchByName() bool {
	return r.inner.CanSearchByName()
}

func (r *RetryScraper) SearchByHash(ctx context.Context, query SearchQuery) (*Metadata, error) {
	return r.doWithRetry(ctx, func() (*Metadata, error) {
		return r.inner.SearchByHash(ctx, query)
	})
}

func (r *RetryScraper) SearchByName(ctx context.Context, query SearchQuery) (*Metadata, error) {
	return r.doWithRetry(ctx, func() (*Metadata, error) {
		return r.inner.SearchByName(ctx, query)
	})
}

func (r *RetryScraper) doWithRetry(ctx context.Context, fn func() (*Metadata, error)) (*Metadata, error) {
	var lastErr error
	delay := r.baseDelay

	for i := 0; i <= r.maxRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		meta, err := fn()
		if err == nil {
			return meta, nil
		}

		// The provider error may embed the request URL, so the credentials are
		// masked before the error is printed or returned.
		lastErr = sanitizeError(err)

		// A cancelled run must not wait for the next attempt.
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		// Only a transient failure is retried: an authentication, permission
		// or quota rejection would just burn the quota of the provider.
		if !IsTransient(lastErr) {
			slog.Error("the provider request failed with a permanent error and is not retried",
				"provider", r.inner.Name(), "attempt", i+1, "error", lastErr)
			return nil, lastErr
		}

		slog.Warn("the provider request failed and is retried",
			"provider", r.inner.Name(), "attempt", i+1, "delay", delay, "error", lastErr)

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
			delay *= 2 // Backoff exponencial
		}
	}

	return nil, fmt.Errorf("máximos reintentos alcanzados: %w", lastErr)
}
