package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store is the only persistence seam. Handlers depend on this interface,
// never on SQL. A Postgres fallback can implement it later.
type Store interface {
	ListFragrances(owned *bool) ([]Fragrance, error)
	GetFragrance(id string) (*Fragrance, error)
	CreateFragrance(f Fragrance, links []BookmarkLink) error
	// UpdateFragrance rewrites only the fragrance row. Bookmarks are
	// owned by the add/delete link operations and are never rewritten
	// here, so an edit cannot clobber a concurrent bookmark change.
	UpdateFragrance(f Fragrance) error
	DeleteFragrance(id string) error
	AddLink(fragranceID string, link BookmarkLink) error
	UpdateLink(link BookmarkLink) error
	DeleteLink(linkID string) error
	LinksForFragrance(fragranceID string) ([]BookmarkLink, error)
	Backup(dir string) (string, error)
	Close() error
}

// ErrDuplicateURL reports an exact-URL bookmark that already exists for
// the fragrance. Handlers map it to 409 Conflict.
var ErrDuplicateURL = errors.New("url already saved for this fragrance")

// ErrLinkNotFound reports an update or delete that matched no bookmark.
// Handlers map it to 404 Not Found.
var ErrLinkNotFound = errors.New("bookmark not found")

type sqliteStore struct {
	db   *sql.DB
	path string
}

func openSQLite(path string) (*sqliteStore, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s := &sqliteStore{db: db, path: path}
	if err := s.ensureSchema(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// ensureSchema creates tables idempotently and refuses a database whose
// stored version is newer than this binary supports.
func (s *sqliteStore) ensureSchema() error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE IF NOT EXISTS fragrances (
			id TEXT PRIMARY KEY,
			brand TEXT NOT NULL,
			name TEXT NOT NULL,
			size_ml INTEGER NOT NULL,
			owned INTEGER NOT NULL DEFAULT 0,
			accords TEXT NOT NULL DEFAULT '',
			ten_ml_id TEXT NOT NULL DEFAULT '',
			frag_year INTEGER NOT NULL DEFAULT 0,
			gender TEXT NOT NULL DEFAULT '',
			family TEXT NOT NULL DEFAULT '',
			key_notes TEXT NOT NULL DEFAULT '',
			character TEXT NOT NULL DEFAULT '',
			info_url TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS retailer_links (
			id TEXT PRIMARY KEY,
			fragrance_id TEXT NOT NULL REFERENCES fragrances(id) ON DELETE CASCADE,
			label TEXT NOT NULL,
			url TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_links_fragrance ON retailer_links(fragrance_id)`,
	}
	for _, stmt := range ddl {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	var version int
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = 'version'`).Scan(&version)
	if err == sql.ErrNoRows {
		if _, err := s.db.Exec(`INSERT INTO meta(key, value) VALUES('version', ?)`, schemaVersion); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		if version > schemaVersion {
			return fmt.Errorf("database schema version %d is newer than supported %d", version, schemaVersion)
		}
		if version < 2 {
			if err := s.migrateV1ToV2(); err != nil {
				return err
			}
		}
		if version < 3 {
			if err := s.migrateV2ToV3(); err != nil {
				return err
			}
		}
		if version < 4 {
			if err := s.migrateV3ToV4(); err != nil {
				return err
			}
		}
	}
	// The unique index is created only after any migration has deduped
	// old rows: a v1 database may hold one URL under two retailers,
	// and creating it earlier would refuse to open a valid database.
	_, err = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_links_fragrance_url ON retailer_links(fragrance_id, url)`)
	return err
}

// migrateV2ToV3 adds the optional accords reference column. Existing
// rows keep the empty default; no data is rewritten.
func (s *sqliteStore) migrateV2ToV3() error {
	cols, err := s.columnNames("fragrances")
	if err != nil {
		return err
	}
	for _, c := range cols {
		if c == "accords" {
			return s.setVersion(3)
		}
	}
	if _, err := s.db.Exec(`ALTER TABLE fragrances ADD COLUMN accords TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	return s.setVersion(3)
}

// migrateV3ToV4 adds the 10ML reference columns for issue #66 (10ML
// id, year, gender, family, key notes, character blurb, info URL).
// Existing rows keep the empty/unknown defaults; no data is rewritten.
func (s *sqliteStore) migrateV3ToV4() error {
	cols, err := s.columnNames("fragrances")
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, c := range cols {
		have[c] = true
	}
	adds := map[string]string{
		"ten_ml_id": `ALTER TABLE fragrances ADD COLUMN ten_ml_id TEXT NOT NULL DEFAULT ''`,
		"frag_year": `ALTER TABLE fragrances ADD COLUMN frag_year INTEGER NOT NULL DEFAULT 0`,
		"gender":    `ALTER TABLE fragrances ADD COLUMN gender TEXT NOT NULL DEFAULT ''`,
		"family":    `ALTER TABLE fragrances ADD COLUMN family TEXT NOT NULL DEFAULT ''`,
		"key_notes": `ALTER TABLE fragrances ADD COLUMN key_notes TEXT NOT NULL DEFAULT ''`,
		"character": `ALTER TABLE fragrances ADD COLUMN character TEXT NOT NULL DEFAULT ''`,
		"info_url":  `ALTER TABLE fragrances ADD COLUMN info_url TEXT NOT NULL DEFAULT ''`,
	}
	for _, name := range []string{"ten_ml_id", "frag_year", "gender", "family", "key_notes", "character", "info_url"} {
		if !have[name] {
			if _, err := s.db.Exec(adds[name]); err != nil {
				return err
			}
		}
	}
	return s.setVersion(4)
}

func (s *sqliteStore) setVersion(v int) error {
	_, err := s.db.Exec(`UPDATE meta SET value = ? WHERE key = 'version'`, v)
	return err
}

// migrateV1ToV2 converts a price-tracking database to bookmarks: the
// retailer name becomes the freeform label, price/freshness columns go,
// and exact-URL duplicates are rejected going forward. Price history is
// discarded (owner decision, grill 2026-11-28). A v1 database may hold
// one URL under two retailers; the migration keeps the first row and
// drops the rest so the post-migration unique index always builds.
func (s *sqliteStore) migrateV1ToV2() error {
	cols, err := s.columnNames("retailer_links")
	if err != nil {
		return err
	}
	has := func(name string) bool {
		for _, c := range cols {
			if c == name {
				return true
			}
		}
		return false
	}
	if has("retailer") && !has("label") {
		if _, err := s.db.Exec(`ALTER TABLE retailer_links RENAME COLUMN retailer TO label`); err != nil {
			return err
		}
	}
	for _, c := range []string{"last_price_minor", "last_price_currency", "last_success_at", "last_attempt_at", "last_failure", "link_status"} {
		if has(c) {
			if _, err := s.db.Exec(fmt.Sprintf(`ALTER TABLE retailer_links DROP COLUMN %s`, c)); err != nil {
				return err
			}
		}
	}
	if _, err := s.db.Exec(`DELETE FROM retailer_links WHERE rowid NOT IN (
		SELECT MIN(rowid) FROM retailer_links GROUP BY fragrance_id, url)`); err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE meta SET value = '2' WHERE key = 'version'`)
	return err
}

func (s *sqliteStore) columnNames(table string) ([]string, error) {
	rows, err := s.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (s *sqliteStore) ListFragrances(owned *bool) ([]Fragrance, error) {
	q := `SELECT id, brand, name, size_ml, owned, accords,
		ten_ml_id, frag_year, gender, family, key_notes, character, info_url FROM fragrances`
	var args []any
	if owned != nil {
		q += ` WHERE owned = ?`
		args = append(args, boolInt(*owned))
	}
	q += ` ORDER BY brand COLLATE NOCASE ASC, name COLLATE NOCASE ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Fragrance
	for rows.Next() {
		var f Fragrance
		var ownedInt int
		if err := rows.Scan(&f.ID, &f.Brand, &f.Name, &f.SizeMl, &ownedInt, &f.Accords,
			&f.TenMlID, &f.Year, &f.Gender, &f.Family, &f.KeyNotes, &f.Character, &f.InfoURL); err != nil {
			return nil, err
		}
		f.Owned = ownedInt != 0
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *sqliteStore) GetFragrance(id string) (*Fragrance, error) {
	var f Fragrance
	var ownedInt int
	err := s.db.QueryRow(`SELECT id, brand, name, size_ml, owned, accords,
		ten_ml_id, frag_year, gender, family, key_notes, character, info_url
		FROM fragrances WHERE id = ?`,
		id).Scan(&f.ID, &f.Brand, &f.Name, &f.SizeMl, &ownedInt, &f.Accords,
		&f.TenMlID, &f.Year, &f.Gender, &f.Family, &f.KeyNotes, &f.Character, &f.InfoURL)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.Owned = ownedInt != 0
	return &f, nil
}

func (s *sqliteStore) CreateFragrance(f Fragrance, links []BookmarkLink) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO fragrances(id, brand, name, size_ml, owned, accords,
			ten_ml_id, frag_year, gender, family, key_notes, character, info_url)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, f.ID, f.Brand, f.Name, f.SizeMl,
			boolInt(f.Owned), f.Accords, f.TenMlID, f.Year, f.Gender, f.Family,
			f.KeyNotes, f.Character, f.InfoURL); err != nil {
			return err
		}
		return insertLinks(tx, f.ID, links)
	})
}

func (s *sqliteStore) UpdateFragrance(f Fragrance) error {
	_, err := s.db.Exec(`UPDATE fragrances SET brand = ?, name = ?, size_ml = ?, owned = ?, accords = ?,
		ten_ml_id = ?, frag_year = ?, gender = ?, family = ?, key_notes = ?, character = ?, info_url = ?
		WHERE id = ?`, f.Brand, f.Name, f.SizeMl, boolInt(f.Owned), f.Accords,
		f.TenMlID, f.Year, f.Gender, f.Family, f.KeyNotes, f.Character, f.InfoURL, f.ID)
	return err
}

func insertLinks(tx *sql.Tx, fragranceID string, links []BookmarkLink) error {
	for _, l := range links {
		if strings.TrimSpace(l.URL) == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO retailer_links(id, fragrance_id, label, url)
			VALUES(?, ?, ?, ?)`, l.ID, fragranceID, l.Label, l.URL); err != nil {
			return err
		}
	}
	return nil
}

func (s *sqliteStore) DeleteFragrance(id string) error {
	_, err := s.db.Exec(`DELETE FROM fragrances WHERE id = ?`, id)
	return err
}

// AddLink saves one bookmark for a fragrance. Labels are freeform and
// several bookmarks may coexist; only an exact-URL duplicate is
// rejected, so nothing is ever silently overwritten.
// AddLink saves one bookmark. An exact-URL duplicate for the same
// fragrance is rejected with ErrDuplicateURL instead of replacing.
func (s *sqliteStore) AddLink(fragranceID string, link BookmarkLink) error {
	return s.tx(func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM retailer_links
			WHERE fragrance_id = ? AND url = ?`, fragranceID, link.URL).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return ErrDuplicateURL
		}
		_, err := tx.Exec(`INSERT INTO retailer_links(id, fragrance_id, label, url)
			VALUES(?, ?, ?, ?)`, link.ID, fragranceID, link.Label, link.URL)
		return err
	})
}

// UpdateLink rewrites one bookmark's label and URL. An exact-URL
// duplicate elsewhere on the same fragrance is rejected with
// ErrDuplicateURL; a bookmark that does not exist reports
// ErrLinkNotFound.
func (s *sqliteStore) UpdateLink(l BookmarkLink) error {
	return s.tx(func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM retailer_links
			WHERE fragrance_id = ? AND url = ? AND id <> ?`,
			l.FragranceID, l.URL, l.ID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return ErrDuplicateURL
		}
		res, err := tx.Exec(`UPDATE retailer_links SET label = ?, url = ?
			WHERE id = ? AND fragrance_id = ?`, l.Label, l.URL, l.ID, l.FragranceID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrLinkNotFound
		}
		return nil
	})
}

func (s *sqliteStore) DeleteLink(linkID string) error {
	_, err := s.db.Exec(`DELETE FROM retailer_links WHERE id = ?`, linkID)
	return err
}

func (s *sqliteStore) LinksForFragrance(fragranceID string) ([]BookmarkLink, error) {
	rows, err := s.db.Query(`SELECT id, fragrance_id, label, url
		FROM retailer_links WHERE fragrance_id = ? ORDER BY label COLLATE NOCASE ASC`, fragranceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BookmarkLink
	for rows.Next() {
		var l BookmarkLink
		if err := rows.Scan(&l.ID, &l.FragranceID, &l.Label, &l.URL); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Backup checkpoints the WAL then copies the self-contained database file.
func (s *sqliteStore) Backup(dir string) (string, error) {
	if _, err := s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return "", err
	}
	name := fmt.Sprintf("fragtrack-%s.db", time.Now().UTC().Format("20060102-150405"))
	return copyFile(s.path, dir+"/"+name)
}

func (s *sqliteStore) Close() error { return s.db.Close() }

func (s *sqliteStore) tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
