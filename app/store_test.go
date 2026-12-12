package main

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *sqliteStore {
	t.Helper()
	s, err := openSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestStoreRoundTripAndOrdering(t *testing.T) {
	s := newTestStore(t)
	creed := Fragrance{ID: "b", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	chanel := Fragrance{ID: "a", Brand: "Chanel", Name: "Bleu", SizeMl: 50}
	dior := Fragrance{ID: "c", Brand: "Dior", Name: "Sauvage", SizeMl: 200, Owned: true}
	for _, f := range []Fragrance{creed, chanel, dior} {
		if err := s.CreateFragrance(f, nil); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	all, err := s.ListFragrances(nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 3 || all[0].Brand != "Chanel" || all[1].Brand != "Creed" || all[2].Brand != "Dior" {
		t.Fatalf("ordering: %+v", all)
	}
	owned := false
	buyList, err := s.ListFragrances(&owned)
	if err != nil || len(buyList) != 2 {
		t.Fatalf("buy list: %+v, %v", buyList, err)
	}
	want := true
	ownedList, err := s.ListFragrances(&want)
	if err != nil || len(ownedList) != 1 || ownedList[0].Brand != "Dior" {
		t.Fatalf("owned list: %+v, %v", ownedList, err)
	}
}

func TestStoreBookmarkOrdering(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	links := []BookmarkLink{
		{ID: "l1", Label: "Zeta", URL: "https://example.com/z"},
		{ID: "l2", Label: "alpha", URL: "https://example.com/a"},
	}
	if err := s.CreateFragrance(f, links); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, _ := s.LinksForFragrance("f1")
	if len(got) != 2 || got[0].Label != "alpha" || got[1].Label != "Zeta" {
		t.Fatalf("label ordering: %+v", got)
	}
}

func TestStoreAddRemoveLink(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, nil); err != nil {
		t.Fatalf("create: %v", err)
	}
	// Add a first bookmark after creation.
	if err := s.AddLink("f1", BookmarkLink{ID: "l1", Label: "Amazon", URL: "https://example.com/a"}); err != nil {
		t.Fatalf("add link: %v", err)
	}
	links, _ := s.LinksForFragrance("f1")
	if len(links) != 1 || links[0].Label != "Amazon" {
		t.Fatalf("after add: %+v", links)
	}
	// An exact-URL duplicate is rejected, even under a new label.
	if err := s.AddLink("f1", BookmarkLink{ID: "l2", Label: "Renamed", URL: "https://example.com/a"}); !errors.Is(err, ErrDuplicateURL) {
		t.Fatalf("duplicate url: got %v, want ErrDuplicateURL", err)
	}
	links, _ = s.LinksForFragrance("f1")
	if len(links) != 1 {
		t.Fatalf("duplicate must not store: %+v", links)
	}
	// Add a second bookmark, then remove it; the first stays.
	if err := s.AddLink("f1", BookmarkLink{ID: "l3", Label: "Brand store", URL: "https://example.com/c"}); err != nil {
		t.Fatalf("add second link: %v", err)
	}
	if err := s.DeleteLink("l3"); err != nil {
		t.Fatalf("delete link: %v", err)
	}
	links, _ = s.LinksForFragrance("f1")
	if len(links) != 1 || links[0].Label != "Amazon" {
		t.Fatalf("after remove: %+v", links)
	}
	// Removing the last link leaves the fragrance with no links.
	if err := s.DeleteLink("l1"); err != nil {
		t.Fatalf("delete last link: %v", err)
	}
	links, _ = s.LinksForFragrance("f1")
	if len(links) != 0 {
		t.Fatalf("expected no links: %+v", links)
	}
	if _, err := s.GetFragrance("f1"); err != nil {
		t.Fatalf("fragrance must survive link deletion: %v", err)
	}
}

// TestStoreDeleteFragranceCascadesLinks proves deleting a fragrance
// removes its links: foreign keys are enforced at open, so orphan
// links (as found in the pre-sunset production database) cannot
// accumulate.
func TestStoreDeleteFragranceCascadesLinks(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, []BookmarkLink{
		{ID: "l1", FragranceID: "f1", Label: "Shop", URL: "https://example.com/a"},
		{ID: "l2", FragranceID: "f1", Label: "Store", URL: "https://example.com/b"},
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.DeleteFragrance("f1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM retailer_links`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected cascade delete of links, %d remain", n)
	}
}

// TestStoreMigrateV1ToV2 proves an existing price-tracking database
// opens after the pivot: retailer names become labels, price columns
// go, and the version advances. Price history is discarded by design.
func TestStoreMigrateV1ToV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	// Hand-build a v1 database: old columns, one priced row, version 1.
	raw, err := sql.Open("sqlite", fmt.Sprintf("file:%s", path))
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT)`,
		`INSERT INTO meta(key, value) VALUES('version', '1')`,
		`CREATE TABLE fragrances (id TEXT PRIMARY KEY, brand TEXT NOT NULL, name TEXT NOT NULL, size_ml INTEGER NOT NULL, owned INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO fragrances(id, brand, name, size_ml, owned) VALUES('f1', 'Creed', 'Aventus', 100, 0)`,
		`CREATE TABLE retailer_links (id TEXT PRIMARY KEY, fragrance_id TEXT NOT NULL REFERENCES fragrances(id) ON DELETE CASCADE, retailer TEXT NOT NULL, url TEXT NOT NULL, last_price_minor INTEGER, last_price_currency TEXT, last_success_at TEXT, last_attempt_at TEXT, last_failure TEXT, link_status TEXT NOT NULL DEFAULT 'never-checked')`,
		`INSERT INTO retailer_links(id, fragrance_id, retailer, url, last_price_minor, last_price_currency, link_status) VALUES('l1', 'f1', 'Amazon', 'https://example.com/a', 11000, 'USD', 'ok')`,
		`INSERT INTO retailer_links(id, fragrance_id, retailer, url, link_status) VALUES('l2', 'f1', 'Other shop', 'https://example.com/a', 'failed')`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			_ = raw.Close()
			t.Fatalf("build v1: %v", err)
		}
	}
	_ = raw.Close()

	s, err := openSQLite(path)
	if err != nil {
		t.Fatalf("open migrated: %v", err)
	}
	defer s.Close()
	links, err := s.LinksForFragrance("f1")
	if err != nil {
		t.Fatalf("links after migrate: %v", err)
	}
	// The same URL under two retailers keeps the first row only, so
	// the post-migration unique index always builds.
	if len(links) != 1 || links[0].Label != "Amazon" || links[0].URL != "https://example.com/a" {
		t.Fatalf("retailer must become label: %+v", links)
	}
	cols, _ := s.columnNames("retailer_links")
	for _, c := range cols {
		switch c {
		case "last_price_minor", "last_price_currency", "last_success_at", "last_attempt_at", "last_failure", "link_status", "retailer":
			t.Fatalf("column %q should be gone: %v", c, cols)
		}
	}
	var version int
	if err := s.db.QueryRow(`SELECT value FROM meta WHERE key = 'version'`).Scan(&version); err != nil {
		t.Fatalf("version: %v", err)
	}
	// A v1 database chains through every migration to the current version.
	if version != schemaVersion {
		t.Fatalf("version: got %d, want %d", version, schemaVersion)
	}
}

// TestStoreMigrateV2ToV3 proves a bookmark database without the accords
// column opens read-write: the column appears with the empty default,
// existing rows are untouched, and the version advances to 3.
func TestStoreMigrateV2ToV3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	raw, err := sql.Open("sqlite", fmt.Sprintf("file:%s", path))
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT)`,
		`INSERT INTO meta(key, value) VALUES('version', '2')`,
		`CREATE TABLE fragrances (id TEXT PRIMARY KEY, brand TEXT NOT NULL, name TEXT NOT NULL, size_ml INTEGER NOT NULL, owned INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO fragrances(id, brand, name, size_ml, owned) VALUES('f1', 'Creed', 'Aventus', 100, 0)`,
		`CREATE TABLE retailer_links (id TEXT PRIMARY KEY, fragrance_id TEXT NOT NULL REFERENCES fragrances(id) ON DELETE CASCADE, label TEXT NOT NULL, url TEXT NOT NULL)`,
		`INSERT INTO retailer_links(id, fragrance_id, label, url) VALUES('l1', 'f1', 'Amazon', 'https://example.com/a')`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			_ = raw.Close()
			t.Fatalf("build v2: %v", err)
		}
	}
	_ = raw.Close()

	s, err := openSQLite(path)
	if err != nil {
		t.Fatalf("open migrated: %v", err)
	}
	defer s.Close()
	got, err := s.GetFragrance("f1")
	if err != nil || got == nil {
		t.Fatalf("fragrance after migrate: %+v, %v", got, err)
	}
	if got.Brand != "Creed" || got.Accords != "" {
		t.Fatalf("rows untouched, accords default: %+v", got)
	}
	links, err := s.LinksForFragrance("f1")
	if err != nil || len(links) != 1 {
		t.Fatalf("links after migrate: %+v, %v", links, err)
	}
	var version int
	if err := s.db.QueryRow(`SELECT value FROM meta WHERE key = 'version'`).Scan(&version); err != nil {
		t.Fatalf("version: %v", err)
	}
	// A v2 database chains through every migration to the current version.
	if version != schemaVersion {
		t.Fatalf("version: got %d, want %d", version, schemaVersion)
	}
	got, err = s.GetFragrance("f1")
	if err != nil || got == nil {
		t.Fatalf("fragrance after migrate: %+v, %v", got, err)
	}
	if got.TenMlID != "" || got.Year != 0 || got.Gender != "" || got.Family != "" ||
		got.KeyNotes != "" || got.Character != "" || got.InfoURL != "" {
		t.Fatalf("reference columns must default empty: %+v", got)
	}
}

// TestStoreMigrateV3ToV4 proves an accords-era database opens
// read-write: the 10ML reference columns appear with empty/unknown
// defaults, existing rows are untouched, and the version advances.
func TestStoreMigrateV3ToV4(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	raw, err := sql.Open("sqlite", fmt.Sprintf("file:%s", path))
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT)`,
		`INSERT INTO meta(key, value) VALUES('version', '3')`,
		`CREATE TABLE fragrances (id TEXT PRIMARY KEY, brand TEXT NOT NULL, name TEXT NOT NULL, size_ml INTEGER NOT NULL, owned INTEGER NOT NULL DEFAULT 0, accords TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO fragrances(id, brand, name, size_ml, owned, accords) VALUES('f1', 'Dior', 'Sauvage', 100, 0, 'fresh, spicy')`,
		`CREATE TABLE retailer_links (id TEXT PRIMARY KEY, fragrance_id TEXT NOT NULL REFERENCES fragrances(id) ON DELETE CASCADE, label TEXT NOT NULL, url TEXT NOT NULL)`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			_ = raw.Close()
			t.Fatalf("build v3: %v", err)
		}
	}
	_ = raw.Close()

	s, err := openSQLite(path)
	if err != nil {
		t.Fatalf("open migrated: %v", err)
	}
	defer s.Close()
	got, err := s.GetFragrance("f1")
	if err != nil || got == nil {
		t.Fatalf("fragrance after migrate: %+v, %v", got, err)
	}
	if got.Brand != "Dior" || got.Accords != "fresh, spicy" {
		t.Fatalf("rows untouched: %+v", got)
	}
	if got.TenMlID != "" || got.Year != 0 || got.InfoURL != "" {
		t.Fatalf("reference columns must default empty: %+v", got)
	}
	var version int
	if err := s.db.QueryRow(`SELECT value FROM meta WHERE key = 'version'`).Scan(&version); err != nil {
		t.Fatalf("version: %v", err)
	}
	if version != schemaVersion {
		t.Fatalf("version: got %d, want %d", version, schemaVersion)
	}
}

func TestStoreVersionGuard(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.db.Exec(`UPDATE meta SET value = ? WHERE key = 'version'`, schemaVersion+1); err != nil {
		t.Fatalf("bump version: %v", err)
	}
	_ = s.Close()
	if _, err := openSQLite(filepath.Join(filepath.Dir(s.path), "test.db")); err == nil {
		t.Fatal("expected version guard refusal, got nil error")
	}
}

// TestUpdateLink rewrites one bookmark's label and URL. An exact-URL
// duplicate elsewhere on the same fragrance is rejected, and an
// unknown link reports ErrLinkNotFound.
func TestUpdateLink(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, []BookmarkLink{
		{ID: "l1", Label: "Amazon", URL: "https://example.com/a"},
		{ID: "l2", Label: "Brand store", URL: "https://example.com/b"},
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.UpdateLink(BookmarkLink{ID: "l1", FragranceID: "f1", Label: "Renamed", URL: "https://example.com/c"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	links, _ := s.LinksForFragrance("f1")
	var got *BookmarkLink
	for i := range links {
		if links[i].ID == "l1" {
			got = &links[i]
		}
	}
	if got == nil || got.Label != "Renamed" || got.URL != "https://example.com/c" {
		t.Fatalf("update must rewrite: %+v", links)
	}
	// Exact-URL duplicate of the other link is rejected.
	if err := s.UpdateLink(BookmarkLink{ID: "l1", FragranceID: "f1", Label: "X", URL: "https://example.com/b"}); !errors.Is(err, ErrDuplicateURL) {
		t.Fatalf("duplicate url: got %v, want ErrDuplicateURL", err)
	}
	// Same URL on itself is fine (rename only).
	if err := s.UpdateLink(BookmarkLink{ID: "l1", FragranceID: "f1", Label: "Renamed again", URL: "https://example.com/c"}); err != nil {
		t.Fatalf("rename with same url: %v", err)
	}
	// Unknown link reports not found.
	if err := s.UpdateLink(BookmarkLink{ID: "nope", FragranceID: "f1", Label: "X", URL: "https://example.com/z"}); !errors.Is(err, ErrLinkNotFound) {
		t.Fatalf("unknown link: got %v, want ErrLinkNotFound", err)
	}
	// Right link, wrong fragrance reports not found.
	if err := s.UpdateLink(BookmarkLink{ID: "l1", FragranceID: "other", Label: "X", URL: "https://example.com/z"}); !errors.Is(err, ErrLinkNotFound) {
		t.Fatalf("wrong fragrance: got %v, want ErrLinkNotFound", err)
	}
}
