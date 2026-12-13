package db

import (
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// DefaultMaxAttempts is the number of processing attempts a file gets before
// it is left out of the pending files of a resumed session.
const DefaultMaxAttempts = 3

// MaxAttemptsConfigKey is the configuration key that holds the maximum number
// of processing attempts per file.
const MaxAttemptsConfigKey = "max_attempts"

type Session struct {
	ID        int64
	RootPath  string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type SessionFile struct {
	ID              int64
	SessionID       int64
	RelativePath    string
	Filename        string
	ContainerPath   sql.NullString
	HashMD5         sql.NullString
	HashSHA1        sql.NullString
	HashCRC32       sql.NullString
	NameMetadata    sql.NullString
	RegionMetadata  sql.NullString
	YearMetadata    sql.NullString
	CompanyMetadata sql.NullString
	NewName         sql.NullString
	Status          string
	ErrorMessage    sql.NullString
	// Attempts is the number of times the file was processed. A resumed
	// session leaves out the files that reached the maximum number of
	// attempts.
	Attempts int
}

func (db *DB) CreateSession(rootPath string) (int64, error) {
	query := `INSERT INTO sessions (root_path, status) VALUES (?, ?)`
	res, err := db.Conn.Exec(query, rootPath, "running")
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) GetLatestSession() (*Session, error) {
	query := `SELECT id, root_path, status, created_at, updated_at FROM sessions ORDER BY id DESC LIMIT 1`
	row := db.Conn.QueryRow(query)

	var s Session
	err := row.Scan(&s.ID, &s.RootPath, &s.Status, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// GetSessionByID returns the session with the given id.
//
// It is used to resolve the session that owns a file: the root path of a file
// is the one of its own session, not the one of the latest session.
func (db *DB) GetSessionByID(id int64) (*Session, error) {
	query := `SELECT id, root_path, status, created_at, updated_at FROM sessions WHERE id = ?`
	row := db.Conn.QueryRow(query, id)

	var s Session
	err := row.Scan(&s.ID, &s.RootPath, &s.Status, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (db *DB) UpdateSessionStatus(id int64, status string) error {
	query := `UPDATE sessions SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`
	_, err := db.Conn.Exec(query, status, id)
	return err
}

func (db *DB) AddFile(file SessionFile) (int64, error) {
	query := `
		INSERT INTO session_files (
			session_id, relative_path, filename, container_path, 
			status
		) VALUES (?, ?, ?, ?, ?)
	`
	res, err := db.Conn.Exec(query,
		file.SessionID, file.RelativePath, file.Filename, file.ContainerPath,
		"pending",
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) UpdateFileMetadata(file SessionFile) error {
	query := `
		UPDATE session_files SET
			hash_md5 = ?, hash_sha1 = ?, hash_crc32 = ?,
			name_metadata = ?, region_metadata = ?, year_metadata = ?, company_metadata = ?,
			new_name = ?, status = ?, error_message = ?
		WHERE id = ?
	`
	_, err := db.Conn.Exec(query,
		file.HashMD5, file.HashSHA1, file.HashCRC32,
		file.NameMetadata, file.RegionMetadata, file.YearMetadata, file.CompanyMetadata,
		file.NewName, file.Status, file.ErrorMessage,
		file.ID,
	)
	return err
}

// UpdateFilePaths persists the paths of a file after a physical rename, so
// the database keeps matching the files on disk and the row can be renamed
// again.
//
// The container path is the path of the archive that holds the file, or an
// invalid value for a file that lives outside an archive.
func (db *DB) UpdateFilePaths(id int64, relativePath, filename string, containerPath sql.NullString) error {
	query := `UPDATE session_files SET relative_path = ?, filename = ?, container_path = ? WHERE id = ?`
	_, err := db.Conn.Exec(query, relativePath, filename, containerPath, id)
	return err
}

// MaxAttempts returns the maximum number of processing attempts per file.
//
// The value comes from the configuration table (key max_attempts): a missing
// key keeps the default and an invalid value is reported and ignored. A
// database failure is returned to the caller, so it is never mistaken for a
// missing key.
func (db *DB) MaxAttempts() (int, error) {
	raw, err := db.GetConfigWithError(MaxAttemptsConfigKey, strconv.Itoa(DefaultMaxAttempts))
	if err != nil {
		return DefaultMaxAttempts, fmt.Errorf("read config %q: %w", MaxAttemptsConfigKey, err)
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		slog.Warn("invalid configuration value", "key", MaxAttemptsConfigKey, "value", raw, "error", err)
		return DefaultMaxAttempts, nil
	}
	if value < 0 {
		slog.Warn("invalid configuration value", "key", MaxAttemptsConfigKey, "value", raw,
			"reason", "a negative value is not allowed")
		return DefaultMaxAttempts, nil
	}
	return value, nil
}

// IncrementFileAttempts increments the attempt counter of a file and returns
// the new value.
//
// The counter is the number of times the file was processed: a resumed
// session uses it to leave out the files that failed too many times. A
// missing file is reported instead of being counted as a silent success.
func (db *DB) IncrementFileAttempts(id int64) (int, error) {
	query := `UPDATE session_files SET attempts = attempts + 1 WHERE id = ?`
	result, err := db.Conn.Exec(query, id)
	if err != nil {
		return 0, fmt.Errorf("increment the attempts of file %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("increment the attempts of file %d: %w", id, err)
	}
	if affected == 0 {
		return 0, fmt.Errorf("increment the attempts of file %d: the file does not exist", id)
	}

	var attempts int
	if err := db.Conn.QueryRow(`SELECT attempts FROM session_files WHERE id = ?`, id).Scan(&attempts); err != nil {
		return 0, fmt.Errorf("read the attempts of file %d: %w", id, err)
	}
	return attempts, nil
}

// sessionFileColumns son las columnas que cargan las consultas de los
// ficheros de una sesión.
//
// Coinciden con las columnas que UpdateFileMetadata escribe, más las que
// identifican el fichero: un fichero releído tiene que llegar con sus
// huellas y sus metadatos, o el siguiente guardado los borraría.
const sessionFileColumns = "id, session_id, relative_path, filename, container_path, " +
	"hash_md5, hash_sha1, hash_crc32, " +
	"name_metadata, region_metadata, year_metadata, company_metadata, " +
	"new_name, status, error_message, attempts"

// scanSessionFile lee una fila de session_files.
//
// Los destinos siguen el orden de sessionFileColumns: un desajuste lo
// denuncia el driver como un error de lectura, nunca como un dato corrupto.
func scanSessionFile(scan func(dest ...any) error) (SessionFile, error) {
	var f SessionFile
	err := scan(
		&f.ID, &f.SessionID, &f.RelativePath, &f.Filename, &f.ContainerPath,
		&f.HashMD5, &f.HashSHA1, &f.HashCRC32,
		&f.NameMetadata, &f.RegionMetadata, &f.YearMetadata, &f.CompanyMetadata,
		&f.NewName, &f.Status, &f.ErrorMessage, &f.Attempts,
	)
	if err != nil {
		return SessionFile{}, err
	}
	return f, nil
}

// GetPendingFiles returns the files of the session that still have to be
// processed.
//
// The files that are already identified are left out, and so are the files
// that reached the maximum number of attempts (configuration key
// max_attempts): a resumed session must not process the same failed file
// forever.
//
// The files carry every column that UpdateFileMetadata writes, so a file that
// is queued again keeps its hashes and its metadata.
func (db *DB) GetPendingFiles(sessionID int64) ([]SessionFile, error) {
	maxAttempts, err := db.MaxAttempts()
	if err != nil {
		return nil, err
	}
	query := `SELECT ` + sessionFileColumns + `
		FROM session_files
		WHERE session_id = ? AND status NOT IN ('found', 'renamed')`
	args := []any{sessionID}
	// A limit of 0 means "no limit", the same meaning the rate limiter and the
	// quota limits use. Without it, a file would never be queued again.
	if maxAttempts > 0 {
		query += ` AND attempts < ?`
		args = append(args, maxAttempts)
	}
	query += ` ORDER BY id`
	rows, err := db.Conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []SessionFile
	for rows.Next() {
		f, err := scanSessionFile(rows.Scan)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	// Iteration errors are reported by rows.Err, they are not visible in the
	// scan of a single row.
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

// GetFileByID returns a file of a session.
//
// The file carries every column that UpdateFileMetadata writes, so a file
// that is read again (to rename it, for example) keeps its hashes and its
// metadata.
func (db *DB) GetFileByID(id int64) (*SessionFile, error) {
	query := `SELECT ` + sessionFileColumns + ` FROM session_files WHERE id = ?`
	row := db.Conn.QueryRow(query, id)

	f, err := scanSessionFile(row.Scan)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// GetSessionProgress returns the (total, done, failed) counters of a session.
//
// done counts only the files that reached a successful outcome (found or
// renamed): a file that was never identified or that failed is not done.
//
// failed counts the files that ended the session without a successful
// outcome (not_found or error): they are reported apart, so the progress bar
// never presents an unidentified file as a finished one.
//
// A database failure is reported to the caller instead of being replaced by
// zeroes that would hide a broken database.
func (db *DB) GetSessionProgress(sessionID int64) (int, int, int, error) {
	var total, done, failed int
	if err := db.Conn.QueryRow(`SELECT COUNT(*) FROM session_files WHERE session_id = ?`, sessionID).Scan(&total); err != nil {
		return 0, 0, 0, fmt.Errorf("count session files: %w", err)
	}
	if err := db.Conn.QueryRow(`SELECT COUNT(*) FROM session_files WHERE session_id = ? AND status IN ('found', 'renamed')`, sessionID).Scan(&done); err != nil {
		return 0, 0, 0, fmt.Errorf("count finished session files: %w", err)
	}
	if err := db.Conn.QueryRow(`SELECT COUNT(*) FROM session_files WHERE session_id = ? AND status IN ('not_found', 'error')`, sessionID).Scan(&failed); err != nil {
		return 0, 0, 0, fmt.Errorf("count failed session files: %w", err)
	}
	return total, done, failed, nil
}
