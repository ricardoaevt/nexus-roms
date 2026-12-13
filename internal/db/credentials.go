package db

import (
	"fmt"
	"romsRename/internal/crypto"
)

type APICredentials struct {
	Provider     string
	Username     string
	Password     string
	APIKey       string
	BaseURL      string
	IsActive     bool
	SearchByHash bool
	SearchByName bool
}

func (db *DB) SaveCredentials(creds APICredentials) error {
	key, err := crypto.GetKey()
	if err != nil {
		return fmt.Errorf("get crypto key: %w", err)
	}

	encPass := ""
	if creds.Password != "" {
		var err error
		encPass, err = crypto.Encrypt(creds.Password, key)
		if err != nil {
			return err
		}
	}

	encKey := ""
	if creds.APIKey != "" {
		var err error
		encKey, err = crypto.Encrypt(creds.APIKey, key)
		if err != nil {
			return err
		}
	}

	query := `
		INSERT INTO api_credentials (provider, username, password, api_key, base_url, is_active, search_by_hash, search_by_name)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(provider) DO UPDATE SET
			username=excluded.username,
			password=CASE WHEN excluded.password='' THEN api_credentials.password ELSE excluded.password END,
			api_key=CASE WHEN excluded.api_key='' THEN api_credentials.api_key ELSE excluded.api_key END,
			base_url=CASE WHEN excluded.base_url='' THEN api_credentials.base_url ELSE excluded.base_url END,
			is_active=excluded.is_active,
			search_by_hash=excluded.search_by_hash,
			search_by_name=excluded.search_by_name
	`
	_, err = db.Conn.Exec(query,
		creds.Provider,
		creds.Username,
		encPass,
		encKey,
		creds.BaseURL,
		creds.IsActive,
		creds.SearchByHash,
		creds.SearchByName,
	)
	return err
}

func (db *DB) GetCredentials(provider string) (*APICredentials, error) {
	query := `SELECT provider, username, password, api_key, base_url, is_active, search_by_hash, search_by_name FROM api_credentials WHERE provider = ?`
	row := db.Conn.QueryRow(query, provider)

	var creds APICredentials
	var encPass, encKey string
	err := row.Scan(&creds.Provider, &creds.Username, &encPass, &encKey, &creds.BaseURL, &creds.IsActive, &creds.SearchByHash, &creds.SearchByName)
	if err != nil {
		return nil, err
	}

	key, err := crypto.GetKey()
	if err != nil {
		return nil, fmt.Errorf("get crypto key: %w", err)
	}
	if encPass != "" {
		password, err := crypto.Decrypt(encPass, key)
		if err != nil {
			return nil, fmt.Errorf("decrypt password of provider %q: %w", provider, err)
		}
		creds.Password = password
	}
	if encKey != "" {
		apiKey, err := crypto.Decrypt(encKey, key)
		if err != nil {
			return nil, fmt.Errorf("decrypt api key of provider %q: %w", provider, err)
		}
		creds.APIKey = apiKey
	}

	return &creds, nil
}
