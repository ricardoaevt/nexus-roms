package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"romsRename/internal/db"
	"time"
)

type TheGamesDBClient struct {
	creds    *db.APICredentials
	http     *http.Client
	database *db.DB
}

func NewTheGamesDBClient(creds *db.APICredentials, database *db.DB) *TheGamesDBClient {
	return &TheGamesDBClient{
		creds:    creds,
		database: database,
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (s *TheGamesDBClient) Name() string {
	return "TheGamesDB"
}

func (s *TheGamesDBClient) CanSearchByHash() bool {
	return s.creds.SearchByHash
}

func (s *TheGamesDBClient) CanSearchByName() bool {
	return s.creds.SearchByName
}

func (s *TheGamesDBClient) doRequest(ctx context.Context, apiPath string, params url.Values) ([]byte, error) {
	baseURL := "https://api.thegamesdb.net/v1"
	if s.creds.BaseURL != "" {
		baseURL = s.creds.BaseURL
	}

	params.Set("apikey", s.creds.APIKey)
	fullURL := fmt.Sprintf("%s/%s?%s", baseURL, apiPath, params.Encode())

	// The monthly quota of the provider is consumed before the request: a
	// provider that reached its limit is not called again.
	if _, err := consumeQuota(s.database, providerTheGamesDB); err != nil {
		return nil, fmt.Errorf("%s quota: %w", s.Name(), err)
	}

	// The URL carries the api key, so it is never printed as it is.
	slog.Info("the provider request is sent", "provider", s.Name(), "url", maskSecrets(fullURL))

	req, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
	if err != nil {
		return nil, sanitizeError(err)
	}

	resp, err := s.http.Do(req)
	if err != nil {
		// The transport error embeds the request URL: the api key is masked
		// before the error is reported.
		return nil, sanitizeError(err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		// The answer is processed below.
	case http.StatusNotFound:
		// The game is unknown to the provider: it is not a failure, the
		// caller falls back to the search by name. The orchestrator tells an
		// unknown game apart from a provider that failed, so a 404 must not
		// arrive as an error.
		return nil, nil
	default:
		// The status of the answer is translated into a classified error: an
		// authentication, permission or quota rejection must not be retried.
		return nil, &HTTPError{Status: resp.StatusCode, StatusText: resp.Status}
	}

	return io.ReadAll(resp.Body)
}

func (s *TheGamesDBClient) SearchByHash(ctx context.Context, query SearchQuery) (*Metadata, error) {
	// The API expects the SHA1 of the rom: a search with the MD5 never
	// matches. Without a SHA1 there is nothing to search for, so no request
	// is sent and the quota of the provider is not consumed.
	if s.creds.APIKey == "" || query.HashSHA1 == "" {
		return nil, nil
	}

	params := url.Values{}
	params.Add("hash", query.HashSHA1)

	body, err := s.doRequest(ctx, "Games/ByHash", params)
	if err != nil || body == nil {
		return nil, err
	}

	var res struct {
		Data struct {
			Games []struct {
				GameTitle   string `json:"game_title"`
				ReleaseDate string `json:"release_date"`
			} `json:"games"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}

	if len(res.Data.Games) == 0 {
		return nil, nil
	}

	game := res.Data.Games[0]
	year := ""
	if len(game.ReleaseDate) >= 4 {
		year = game.ReleaseDate[:4]
	}

	return &Metadata{
		Name: game.GameTitle,
		Year: year,
	}, nil
}

func (s *TheGamesDBClient) SearchByName(ctx context.Context, query SearchQuery) (*Metadata, error) {
	if s.creds.APIKey == "" || query.Filename == "" {
		return nil, nil
	}

	params := url.Values{}
	params.Add("name", query.Filename)

	body, err := s.doRequest(ctx, "Games/ByGameName", params)
	if err != nil || body == nil {
		return nil, err
	}

	var res struct {
		Data struct {
			Games []struct {
				GameTitle   string `json:"game_title"`
				ReleaseDate string `json:"release_date"`
			} `json:"games"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}

	if len(res.Data.Games) == 0 {
		return nil, nil
	}

	game := res.Data.Games[0]
	year := ""
	if len(game.ReleaseDate) >= 4 {
		year = game.ReleaseDate[:4]
	}

	return &Metadata{
		Name: game.GameTitle,
		Year: year,
	}, nil
}
