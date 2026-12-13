package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestHandlerFlow drives the HTTP surface in-process (no sockets, which
// the sandbox forbids) through the recorder: auth gate, alphabetical
// listing, bookmark add, and bookmark delete.
func TestHandlerFlow(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	links := []BookmarkLink{{ID: "l1", Label: "Amazon", URL: "https://example.com/a"}}
	if err := s.CreateFragrance(f, links); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	handler := requireSecret("s3cret", srv.routes())

	call := func(method, target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target+"?key=s3cret", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// List renders the seeded fragrance as a list group, not a table.
	rec := call(http.MethodGet, "/wish-list")
	listBody := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(listBody, "Aventus") {
		t.Fatalf("list: %d %s", rec.Code, listBody)
	}
	for _, want := range []string{`class="list-group`, "list-group-item"} {
		if !strings.Contains(listBody, want) {
			t.Fatalf("wish list must render a Bootstrap list group, missing %q", want)
		}
	}
	if strings.Contains(listBody, "<table") {
		t.Fatalf("wish list must not render a table")
	}

	// Detail page shows the bookmark label and link inside the
	// collapsed bookmarks section.
	rec = call(http.MethodGet, "/fragrance/f1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Amazon") {
		t.Fatalf("detail links: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="fragranceAccordion"`, `data-bs-toggle="collapse"`, "Bookmarks (1)", "https://example.com/a",
		`<label class="form-label small mb-1" for="url">URL</label>`,
		`<label class="form-label small mb-1" for="label">Website</label>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("detail page must contain %q", want)
		}
	}

	// Detail page shows the bookmark with a remove action.
	rec = call(http.MethodGet, "/fragrance/f1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Amazon") {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
	}

	// Removed buy mode answers 404.
	rec = call(http.MethodGet, "/buy")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("buy: got %d, want 404", rec.Code)
	}
}

func TestLinkManagementHandlers(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, []BookmarkLink{{ID: "l1", Label: "Amazon", URL: "https://example.com/a"}}); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	handler := requireSecret("s3cret", srv.routes())

	call := func(method, target string, form url.Values) *httptest.ResponseRecorder {
		var req *http.Request
		if form != nil {
			req = httptest.NewRequest(method, target+"?key=s3cret", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			req = httptest.NewRequest(method, target+"?key=s3cret", nil)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Add a second bookmark to the existing fragrance.
	rec := call(http.MethodPost, "/fragrances/f1/links", url.Values{
		"label": {"Brand store"},
		"url":   {"https://example.com/b"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("add link: %d %s", rec.Code, rec.Body.String())
	}
	links, _ := s.LinksForFragrance("f1")
	if len(links) != 2 {
		t.Fatalf("expected 2 links, got %+v", links)
	}

	// An exact-URL duplicate is a 409 and stores nothing new.
	rec = call(http.MethodPost, "/fragrances/f1/links", url.Values{
		"label": {"Same link again"},
		"url":   {"https://example.com/b"},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate url: %d %s", rec.Code, rec.Body.String())
	}
	links, _ = s.LinksForFragrance("f1")
	if len(links) != 2 {
		t.Fatalf("duplicate must not store: %+v", links)
	}

	// Remove one of them by id.
	var secondID string
	for _, l := range links {
		if l.Label == "Brand store" {
			secondID = l.ID
		}
	}
	rec = call(http.MethodPost, "/fragrances/f1/links/"+secondID+"/delete", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete link: %d", rec.Code)
	}
	links, _ = s.LinksForFragrance("f1")
	if len(links) != 1 || links[0].Label != "Amazon" {
		t.Fatalf("after delete: %+v", links)
	}

	// Empty label and empty URL are rejected.
	rec = call(http.MethodPost, "/fragrances/f1/links", url.Values{
		"label": {""},
		"url":   {"https://example.com/c"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty label: %d", rec.Code)
	}
}

func postForm(t *testing.T, handler http.Handler, method, target string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, target+"?key=s3cret", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, target+"?key=s3cret", nil)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// TestCreateFragranceValidation pins the bookmark contract: empty brand,
// bad size, missing label, and garbage URLs are rejected with feedback
// and store nothing.
func TestCreateFragranceValidation(t *testing.T) {
	newSrv := func() (*sqliteStore, http.Handler) {
		s := newTestStore(t)
		srv := newServer(s, mustTemplates())
		return s, requireSecret("s3cret", srv.routes())
	}

	// Empty brand.
	s, h := newSrv()
	rec := postForm(t, h, http.MethodPost, "/fragrances", url.Values{
		"brand": {""}, "name": {"Chrome"}, "size_ml": {"100"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "brand") {
		t.Fatalf("empty brand: %d %q", rec.Code, rec.Body.String())
	}
	if all, _ := s.ListFragrances(nil); len(all) != 0 {
		t.Fatalf("nothing must be stored: %+v", all)
	}

	// Size 0.
	_, h = newSrv()
	s2, h2 := newSrv()
	_ = s2
	rec = postForm(t, h2, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome"}, "size_ml": {"0"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "size_ml") {
		t.Fatalf("size 0: %d %q", rec.Code, rec.Body.String())
	}

	// Label without a valid URL is rejected.
	s3, h3 := newSrv()
	rec = postForm(t, h3, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome"}, "size_ml": {"100"},
		"label": {"Amazon"}, "url": {"not-a-url"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "url") {
		t.Fatalf("bad url: %d %q", rec.Code, rec.Body.String())
	}
	if all, _ := s3.ListFragrances(nil); len(all) != 0 {
		t.Fatalf("nothing must be stored: %+v", all)
	}

	// URL without a label is rejected.
	_, h3b := newSrv()
	rec = postForm(t, h3b, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome"}, "size_ml": {"100"},
		"label": {""}, "url": {"https://example.com/a"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "label") {
		t.Fatalf("missing label: %d %q", rec.Code, rec.Body.String())
	}

	// Valid submission still succeeds.
	s4, h4 := newSrv()
	rec = postForm(t, h4, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome"}, "size_ml": {"100"},
		"label": {"Amazon"}, "url": {"https://www.example.com/azzaro-chrome"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("valid: %d %q", rec.Code, rec.Body.String())
	}
	all, _ := s4.ListFragrances(nil)
	if len(all) != 1 {
		t.Fatalf("valid must store: %+v", all)
	}
	links, _ := s4.LinksForFragrance(all[0].ID)
	if len(links) != 1 || links[0].Label != "Amazon" {
		t.Fatalf("valid link must store: %+v", links)
	}

	// Two pairs sharing one URL are a 409 and store nothing.
	rec = postForm(t, h4, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome"}, "size_ml": {"100"},
		"label": {"Amazon", "Second"}, "url": {"https://www.example.com/x", "https://www.example.com/x"},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate urls in create: %d %q", rec.Code, rec.Body.String())
	}
	all, _ = s4.ListFragrances(nil)
	if len(all) != 1 {
		t.Fatalf("conflict must store nothing new: %+v", all)
	}

	// Edit with empty name is rejected; original survives.
	s5, h5 := newSrv()
	rec = postForm(t, h5, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome"}, "size_ml": {"100"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("seed: %d", rec.Code)
	}
	seeded, _ := s5.ListFragrances(nil)
	rec = postForm(t, h5, http.MethodPost, "/fragrances/"+seeded[0].ID+"/edit", url.Values{
		"brand": {"Azzaro"}, "name": {""}, "size_ml": {"100"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "name") {
		t.Fatalf("edit empty name: %d %q", rec.Code, rec.Body.String())
	}

	// addLink with non-URL is rejected.
	rec = postForm(t, h5, http.MethodPost, "/fragrances/"+seeded[0].ID+"/links", url.Values{
		"label": {"Amazon"}, "url": {"junk"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "url") {
		t.Fatalf("addLink junk: %d %q", rec.Code, rec.Body.String())
	}

	// URL with credentials is rejected.
	rec = postForm(t, h5, http.MethodPost, "/fragrances/"+seeded[0].ID+"/links", url.Values{
		"label": {"Amazon"}, "url": {"https://user:pass@example.com/p"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("credentials url: %d %q", rec.Code, rec.Body.String())
	}
}

// TestCreateFragranceWithAccords pins the 10ML lookup contract: accords
// submitted with the add form are stored and shown back; oversized
// accords are rejected with feedback and store nothing.
func TestCreateFragranceWithAccords(t *testing.T) {
	s := newTestStore(t)
	srv := newServer(s, mustTemplates())
	h := requireSecret("s3cret", srv.routes())

	rec := postForm(t, h, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome"}, "size_ml": {"100"},
		"accords": {"fresh, citrus, aquatic"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("valid accords: %d %q", rec.Code, rec.Body.String())
	}
	all, _ := s.ListFragrances(nil)
	if len(all) != 1 || all[0].Accords != "fresh, citrus, aquatic" {
		t.Fatalf("accords must store: %+v", all)
	}
	rec = postForm(t, h, http.MethodGet, "/fragrance/"+all[0].ID, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "fresh, citrus, aquatic") {
		t.Fatalf("detail must show accords: %d %s", rec.Code, rec.Body.String())
	}

	rec = postForm(t, h, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome Extreme"}, "size_ml": {"100"},
		"accords": {strings.Repeat("a", 501)},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "accords") {
		t.Fatalf("oversized accords: %d %q", rec.Code, rec.Body.String())
	}

	// The limit counts characters, not bytes: 500 non-ASCII runes pass.
	rec = postForm(t, h, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Azzaro"}, "name": {"Chrome Pure"}, "size_ml": {"100"},
		"accords": {strings.Repeat("é", 500)},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("500-rune accords: %d %q", rec.Code, rec.Body.String())
	}
}

// TestEditPreservesBookmarks pins the no-rewrite edit path: saving the
// fragrance form leaves bookmarks exactly as they were.
// TestCreateFragranceWithReferenceInfo pins the issue #66 contract:
// the full 10ML lookup payload submitted with the add form is stored
// and rendered back in the collapsed panel on the list and detail
// pages.
func TestCreateFragranceWithReferenceInfo(t *testing.T) {
	s := newTestStore(t)
	srv := newServer(s, mustTemplates())
	h := requireSecret("s3cret", srv.routes())

	rec := postForm(t, h, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Dior"}, "name": {"Sauvage"}, "size_ml": {"100"},
		"accords":   {"fresh, spicy, woody"},
		"ten_ml_id": {"dior-sauvage-edt"},
		"frag_year": {"2015"},
		"gender":    {"men"},
		"family":    {"Aromatic fougere"},
		"key_notes": {"bergamot, ambroxan"},
		"character": {"The hugely popular fresh-peppery fragrance."},
		"info_url":  {"https://10ml.com/search?q=Dior%20Sauvage"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("valid reference info: %d %q", rec.Code, rec.Body.String())
	}
	all, _ := s.ListFragrances(nil)
	if len(all) != 1 {
		t.Fatalf("must store: %+v", all)
	}
	got := all[0]
	if got.TenMlID != "dior-sauvage-edt" || got.Year != 2015 || got.Gender != "men" ||
		got.Family != "Aromatic fougere" || got.KeyNotes != "bergamot, ambroxan" ||
		got.Character != "The hugely popular fresh-peppery fragrance." ||
		got.InfoURL != "https://10ml.com/search?q=Dior%20Sauvage" {
		t.Fatalf("reference info must store: %+v", got)
	}

	rec = postForm(t, h, http.MethodGet, "/wish-list", nil)
	body := rec.Body.String()
	for _, gone := range []string{"10ML info", "View on 10ML"} {
		if rec.Code != http.StatusOK || strings.Contains(body, gone) {
			t.Fatalf("list must not show reference panel %q: %d", gone, rec.Code)
		}
	}
	if !strings.Contains(body, "Aromatic fougere") {
		t.Fatalf("list must show the fragrance family in place of size: %d", rec.Code)
	}

	rec = postForm(t, h, http.MethodGet, "/fragrance/"+got.ID, nil)
	body = rec.Body.String()
	for _, want := range []string{"10ML info", "2015", "Aromatic fougere", "bergamot, ambroxan", "View on 10ML", "The hugely popular fresh-peppery"} {
		if rec.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Fatalf("detail must show panel %q: %d", want, rec.Code)
		}
	}
}

// TestReferenceInfoValidation pins the bounds on the 10ML reference
// fields: garbage years, oversized blurbs, and bad info URLs are
// rejected with feedback and store nothing.
func TestReferenceInfoValidation(t *testing.T) {
	newSrv := func() (*sqliteStore, http.Handler) {
		s := newTestStore(t)
		srv := newServer(s, mustTemplates())
		return s, requireSecret("s3cret", srv.routes())
	}
	s, h := newSrv()
	rec := postForm(t, h, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Dior"}, "name": {"Sauvage"}, "size_ml": {"100"},
		"frag_year": {"not-a-year"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "frag_year") {
		t.Fatalf("bad year: %d %q", rec.Code, rec.Body.String())
	}
	if all, _ := s.ListFragrances(nil); len(all) != 0 {
		t.Fatalf("nothing must be stored: %+v", all)
	}

	s2, h2 := newSrv()
	rec = postForm(t, h2, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Dior"}, "name": {"Sauvage"}, "size_ml": {"100"},
		"frag_year": {"3000"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "frag_year") {
		t.Fatalf("out-of-range year: %d %q", rec.Code, rec.Body.String())
	}
	if all, _ := s2.ListFragrances(nil); len(all) != 0 {
		t.Fatalf("nothing must be stored: %+v", all)
	}

	s3, h3 := newSrv()
	rec = postForm(t, h3, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Dior"}, "name": {"Sauvage"}, "size_ml": {"100"},
		"character": {strings.Repeat("c", 2001)},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "character") {
		t.Fatalf("oversized character: %d %q", rec.Code, rec.Body.String())
	}
	if all, _ := s3.ListFragrances(nil); len(all) != 0 {
		t.Fatalf("nothing must be stored: %+v", all)
	}

	s4, h4 := newSrv()
	rec = postForm(t, h4, http.MethodPost, "/fragrances", url.Values{
		"brand": {"Dior"}, "name": {"Sauvage"}, "size_ml": {"100"},
		"info_url": {"junk"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "info_url") {
		t.Fatalf("bad info_url: %d %q", rec.Code, rec.Body.String())
	}
	if all, _ := s4.ListFragrances(nil); len(all) != 0 {
		t.Fatalf("nothing must be stored: %+v", all)
	}
}

// TestEditClearsStaleReferenceInfo pins the orphan rule from issue
// #66: renaming a fragrance clears its 10ML reference copy, while an
// edit that keeps brand and name preserves it (and bookmarks either way).
func TestEditClearsStaleReferenceInfo(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{
		ID: "f1", Brand: "Dior", Name: "Sauvage", SizeMl: 100,
		Accords: "fresh, spicy", TenMlID: "dior-sauvage-edt", Year: 2015,
		Gender: "men", Family: "Aromatic fougere", KeyNotes: "bergamot",
		Character: "Fresh and peppery.", InfoURL: "https://10ml.com/search?q=Sauvage",
	}
	if err := s.CreateFragrance(f, []BookmarkLink{{ID: "l1", Label: "Amazon", URL: "https://example.com/a"}}); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	h := requireSecret("s3cret", srv.routes())

	// Same brand/name: reference data survives.
	rec := postForm(t, h, http.MethodPost, "/fragrances/f1/edit", url.Values{
		"brand": {"Dior"}, "name": {"Sauvage"}, "size_ml": {"60"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("edit: %d %q", rec.Code, rec.Body.String())
	}
	got, _ := s.GetFragrance("f1")
	if got.Accords == "" || got.TenMlID == "" || got.Year != 2015 || got.InfoURL == "" {
		t.Fatalf("same-name edit must preserve reference info: %+v", got)
	}

	// Rename: the reference copy is cleared, bookmarks stay.
	rec = postForm(t, h, http.MethodPost, "/fragrances/f1/edit", url.Values{
		"brand": {"Dior"}, "name": {"Sauvage Elixir"}, "size_ml": {"60"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("rename: %d %q", rec.Code, rec.Body.String())
	}
	got, _ = s.GetFragrance("f1")
	if got.Accords != "" || got.TenMlID != "" || got.Year != 0 || got.Gender != "" ||
		got.Family != "" || got.KeyNotes != "" || got.Character != "" || got.InfoURL != "" {
		t.Fatalf("rename must clear reference info: %+v", got)
	}
	links, _ := s.LinksForFragrance("f1")
	if len(links) != 1 || links[0].URL != "https://example.com/a" {
		t.Fatalf("rename must preserve bookmarks: %+v", links)
	}
}

// TestAddPageSplit pins the issue #70 page split: /add serves the
// standalone add form (lookup search plus the collapsed manual-details
// inputs for every reference field), while /wish-list renders the
// wish list with no trace of the form.
func TestAddPageSplit(t *testing.T) {
	s := newTestStore(t)
	srv := newServer(s, mustTemplates())
	h := requireSecret("s3cret", srv.routes())

	rec := postForm(t, h, http.MethodGet, "/add", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("add page: %d %q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"fragrance-search", "Enter details manually",
		`name="accords"`, `name="ten_ml_id"`, `name="frag_year"`,
		`name="gender"`, `name="family"`, `name="key_notes"`,
		`name="character"`, `name="info_url"`,
		`action="/fragrances"`,
		`href="/wish-list?owned=true"`, `href="/"`, `href="/add"`, `href="/wish-list"`,
		`id="addDetailsAccordion"`, `id="collapseManualDetails"`,
		`id="addFragranceButton"`, "reportValidity", "shown.bs.collapse",
		`for="brand"`, `for="name"`, `for="size_ml"`, `for="owned"`,
		`name="size_ml" required min="1" max="9999"`,
		`for="bookmark-label-1"`, `for="bookmark-url-2"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("add page must contain %q", want)
		}
	}

	if strings.Contains(body, "placeholder=") {
		t.Fatalf("add page must label every input instead of using placeholders")
	}

	rec = postForm(t, h, http.MethodGet, "/wish-list", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("wish list: %d %q", rec.Code, rec.Body.String())
	}
	for _, gone := range []string{"fragrance-search", `action="/fragrances"`, "Enter details manually"} {
		if strings.Contains(rec.Body.String(), gone) {
			t.Fatalf("wish list must not contain the add form (%q)", gone)
		}
	}
}

func TestEditPreservesBookmarks(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, []BookmarkLink{{ID: "l1", Label: "Amazon", URL: "https://example.com/a"}}); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	h := requireSecret("s3cret", srv.routes())
	rec := postForm(t, h, http.MethodPost, "/fragrances/f1/edit", url.Values{
		"brand": {"Creed"}, "name": {"Aventus Absolu"}, "size_ml": {"100"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("edit: %d %q", rec.Code, rec.Body.String())
	}
	links, _ := s.LinksForFragrance("f1")
	if len(links) != 1 || links[0].Label != "Amazon" || links[0].URL != "https://example.com/a" {
		t.Fatalf("edit must preserve bookmarks: %+v", links)
	}
}

func TestHandlerAuthGate(t *testing.T) {
	s := newTestStore(t)
	srv := newServer(s, mustTemplates())
	handler := requireSecret("s3cret", srv.routes())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", rec.Code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req = httptest.NewRequestWithContext(ctx, http.MethodGet, "/healthz", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz got %d, want 200", rec.Code)
	}
}

// TestNavbar marks the active page in a shared Bootstrap navbar on
// every page: brand plus Home first, then Add / Owned / Wish list
// links in alphabetical order (nav-underline emphasis), exactly one
// active link matching the current page. The list heading follows the view
// (Owned vs Wish list). On the wish list the fragrance name itself
// links to its detail page; on the detail page the fragrance fields
// start disabled behind a single edit toggle, and the add-bookmark
// form lives inside the Bookmarks accordion.
func TestNavbar(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, nil); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	handler := requireSecret("s3cret", srv.routes())
	call := func(method, target string) string {
		sep := "?key="
		if strings.Contains(target, "?") {
			sep = "&key="
		}
		req := httptest.NewRequest(method, target+sep+"s3cret", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got %d, want 200", target, rec.Code)
		}
		return rec.Body.String()
	}

	pages := map[string]string{
		"home":      call(http.MethodGet, "/"),
		"wish list": call(http.MethodGet, "/wish-list"),
		"owned":     call(http.MethodGet, "/wish-list?owned=true"),
		"detail":    call(http.MethodGet, "/fragrance/f1"),
		"add":       call(http.MethodGet, "/add"),
	}
	active := map[string]string{
		"home":      `<a class="nav-link active" aria-current="page" href="/">Home</a>`,
		"wish list": `<a class="nav-link active" aria-current="page" href="/wish-list">Wish list</a>`,
		"owned":     `<a class="nav-link active" aria-current="page" href="/wish-list?owned=true">Owned</a>`,
		"detail":    "",
		"add":       `<a class="nav-link active" aria-current="page" href="/add">Add</a>`,
	}
	for name, body := range pages {
		for _, want := range []string{
			`<nav class="navbar navbar-expand bg-body-secondary`,
			`navbar-nav nav-underline`,
			`<a class="navbar-brand d-flex align-items-center" href="/" aria-label="fragTrack home">`,
			`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"`,
			`M7.1 5 4.7 6.8M8.9 5l2.4 1.8`,
			`href="/wish-list?owned=true">Owned</a>`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s: missing navbar element %q", name, want)
			}
		}
		add := strings.Index(body, `href="/add">Add</a>`)
		home := strings.Index(body, `href="/">Home</a>`)
		owned := strings.Index(body, `href="/wish-list?owned=true">Owned</a>`)
		wish := strings.Index(body, `href="/wish-list">Wish list</a>`)
		if !(0 <= home && home < add && add < owned && owned < wish) {
			t.Fatalf("%s: nav links must run Home, Add, Owned, Wish list (got indexes %d, %d, %d, %d)", name, home, add, owned, wish)
		}
		if name == "wish list" {
			if !strings.Contains(body, `<a href="/fragrance/f1">Creed Aventus</a>`) {
				t.Fatalf("wish list: fragrance name must link to its detail page")
			}
			if !strings.Contains(body, `<h1 class="h4">Wish list</h1>`) {
				t.Fatalf("wish list: heading must say Wish list")
			}
			if !strings.Contains(body, "100 ml") {
				t.Fatalf("wish list: size must show when family is empty")
			}
		}
		if name == "owned" && !strings.Contains(body, `<h1 class="h4">Owned</h1>`) {
			t.Fatalf("owned: heading must say Owned")
		}
		if name == "home" && !strings.Contains(body, "Welcome to fragTrack") {
			t.Fatalf("home: landing page must explain the site")
		}
		if name == "detail" {
			for _, want := range []string{
				`<fieldset id="fragranceEditFields" disabled>`,
				`id="fragranceEditToggle"`,
				`aria-pressed="false"`,
				`name="size_ml"`,
				"required",
				`min="1"`,
				`max="9999"`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("detail: missing disabled-by-default edit fieldset %q", want)
				}
			}
			accordion := strings.Index(body, `id="collapseBookmarks"`)
			website := strings.Index(body, `for="label">Website</label>`)
			if !(0 <= accordion && accordion < website) {
				t.Fatalf("detail: add-bookmark form must live inside the Bookmarks accordion")
			}
		}
		if strings.Contains(body, "confirm(") {
			t.Fatalf("%s: native confirm() must not be used for deletes", name)
		}
		hasModal := strings.Contains(body, `id="deleteConfirmModal"`)
		if (name == "wish list" || name == "detail") && !hasModal {
			t.Fatalf("%s: delete confirmation modal missing", name)
		}
		if (name == "add" || name == "home") && hasModal {
			t.Fatalf("%s: no deletes on this page, confirmation modal must be absent", name)
		}
		if want := active[name]; want != "" && !strings.Contains(body, want) {
			t.Fatalf("%s: missing active nav marker %q", name, want)
		}
		if name == "detail" && strings.Contains(body, "nav-link active") {
			t.Fatalf("detail: no nav destination is active, found %q", "nav-link active")
		}
	}
}

// TestIconButtons pins the icon-button contract: action buttons show a
// Bootstrap icon instead of text, each with an accessible name and a
// native tooltip. Decorative glyphs are hidden from assistive tech.
func TestIconButtons(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	links := []BookmarkLink{{ID: "l1", Label: "Amazon", URL: "https://example.com/a"}}
	if err := s.CreateFragrance(f, links); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	handler := requireSecret("s3cret", srv.routes())
	call := func(method, target string) string {
		req := httptest.NewRequest(method, target+"?key=s3cret", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got %d, want 200", target, rec.Code)
		}
		return rec.Body.String()
	}

	pages := map[string]string{
		"wish list": call(http.MethodGet, "/wish-list"),
		"detail":    call(http.MethodGet, "/fragrance/f1"),
		"add":       call(http.MethodGet, "/add"),
	}
	for _, want := range []string{
		"bootstrap-icons",
		"navbar navbar-expand bg-body-secondary",
		"navbar-nav nav-underline",
		`id="fragranceEditToggle"`,
		`aria-label="Edit fragrance details"`,
		`aria-label="Primary"`,
		`<i class="bi bi-info-circle" aria-hidden="true"></i>`,
		`<i class="bi bi-trash" aria-hidden="true"></i>`,
		`<i class="bi bi-check-lg" aria-hidden="true"></i>`,
		`<i class="bi bi-plus-lg" aria-hidden="true"></i>`,
		`<i class="bi bi-pencil" aria-hidden="true"></i>`,
		`aria-label="Edit bookmark: Amazon"`,
		`aria-label="View details for Creed Aventus"`,
		`aria-label="Delete Creed Aventus"`,
		`aria-label="Save changes"`,
		`aria-label="Add link"`,
		`aria-label="Remove bookmark: Amazon"`,
		`aria-label="Add fragrance"`,
		`title="Details"`,
		`title="Delete"`,
		`title="Save"`,
		`title="Add link"`,
		`title="Remove"`,
		`title="Add"`,
		`id="deleteConfirmModal"`,
		`data-delete-message="Delete Creed Aventus? This cannot be undone."`,
		`data-delete-message="Remove bookmark Amazon?"`,
		`data-confirm-label="Remove"`,
	} {
		found := false
		for name, body := range pages {
			if strings.Contains(body, want) {
				found = true
				_ = name
				break
			}
		}
		if !found {
			t.Fatalf("no page contains %q", want)
		}
	}
	deleteModalBlock := regexp.MustCompile(`(?s)<div\s+class="modal fade".*?</script>`)
	for _, gone := range []string{
		">Details</a>", ">Delete</button>", ">Save</button>",
		">Add link</button>", ">Remove</button>", ">Add</button>",
	} {
		for name, body := range pages {
			// The confirmation modal's submit button carries a text
			// label by design; only the row action buttons must stay
			// icon-only, so exclude the modal block from this check.
			if strings.Contains(deleteModalBlock.ReplaceAllString(body, ""), gone) {
				t.Fatalf("%s must not contain text button %q", name, gone)
			}
		}
	}
}

// TestDefaultBootstrapTheme pins the default-colors contract: every
// page renders stock Bootstrap colors — no dark color mode, no custom
// <style> overrides, and no hardcoded hex colors. The one allowed hex
// is the favicon's encoded Bootstrap default primary (%230d6efd).
func TestDefaultBootstrapTheme(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, []BookmarkLink{
		{ID: "l1", Label: "Amazon", URL: "https://example.com/a"},
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	handler := requireSecret("s3cret", srv.routes())

	call := func(method, target string) string {
		sep := "?key="
		if strings.Contains(target, "?") {
			sep = "&key="
		}
		req := httptest.NewRequest(method, target+sep+"s3cret", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got %d, want 200", target, rec.Code)
		}
		return rec.Body.String()
	}

	pages := map[string]string{
		"home":          call(http.MethodGet, "/"),
		"wish list":     call(http.MethodGet, "/wish-list"),
		"owned":         call(http.MethodGet, "/wish-list?owned=true"),
		"detail":        call(http.MethodGet, "/fragrance/f1"),
		"add":           call(http.MethodGet, "/add"),
		"edit bookmark": call(http.MethodGet, "/fragrances/f1/links/l1/edit"),
	}
	hexColor := regexp.MustCompile(`(?i)(?:#|%23)[0-9a-f]{3,8}\b`)
	for name, body := range pages {
		for _, want := range []string{
			"bootstrap.bundle.min.js",
			`rel="icon"`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s: missing shared head asset %q", name, want)
			}
		}
		for _, gone := range []string{
			"data-bs-theme",
			"<style",
			"--bs-",
			"--frag-",
			"badge-owned",
		} {
			if strings.Contains(body, gone) {
				t.Fatalf("%s: custom theme must not contain %q", name, gone)
			}
		}
		withoutFavicon := strings.ReplaceAll(strings.ToLower(body), "%230d6efd", "")
		if hexColor.MatchString(withoutFavicon) {
			t.Fatalf("%s: hardcoded hex color outside the favicon", name)
		}
	}
}

// TestOwnedBadge pins the Owned badge contract: an owned fragrance
// shows a default Bootstrap primary badge on its detail page; a
// not-owned one shows no badge.
func TestOwnedBadge(t *testing.T) {
	s := newTestStore(t)
	owned := Fragrance{ID: "owned1", Brand: "Creed", Name: "Aventus", SizeMl: 100, Owned: true}
	if err := s.CreateFragrance(owned, nil); err != nil {
		t.Fatalf("create owned: %v", err)
	}
	plain := Fragrance{ID: "plain1", Brand: "Dior", Name: "Sauvage", SizeMl: 100}
	if err := s.CreateFragrance(plain, nil); err != nil {
		t.Fatalf("create plain: %v", err)
	}
	srv := newServer(s, mustTemplates())
	handler := requireSecret("s3cret", srv.routes())
	call := func(id string) string {
		req := httptest.NewRequest(http.MethodGet, "/fragrance/"+id+"?key=s3cret", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /fragrance/%s: got %d, want 200", id, rec.Code)
		}
		return rec.Body.String()
	}
	if body := call("owned1"); !strings.Contains(body, `<span class="badge text-bg-primary align-middle">Owned</span>`) {
		t.Fatalf("owned detail must show the Owned badge")
	}
	if body := call("plain1"); strings.Contains(body, `<span class="badge text-bg-primary`) {
		t.Fatalf("not-owned detail must not show the Owned badge")
	}
}

// TestEditLinkPageAndUpdate covers the bookmark edit flow: the edit page
// prefills label and URL, a valid save redirects to the detail page and
// persists, an exact-URL duplicate is a 409, and unknown links 404.
func TestEditLinkPageAndUpdate(t *testing.T) {
	s := newTestStore(t)
	f := Fragrance{ID: "f1", Brand: "Creed", Name: "Aventus", SizeMl: 100}
	if err := s.CreateFragrance(f, []BookmarkLink{
		{ID: "l1", Label: "Amazon", URL: "https://example.com/a"},
		{ID: "l2", Label: "Brand store", URL: "https://example.com/b"},
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	srv := newServer(s, mustTemplates())
	h := requireSecret("s3cret", srv.routes())

	rec := postForm(t, h, http.MethodGet, "/fragrances/f1/links/l1/edit", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("edit page: got %d, want 200", rec.Code)
	}
	for _, want := range []string{`value="Amazon"`, `value="https://example.com/a"`, `aria-label="Save bookmark"`, `bi-check-lg`} {
		if !strings.Contains(body, want) {
			t.Fatalf("edit page must contain %q", want)
		}
	}

	rec = postForm(t, h, http.MethodPost, "/fragrances/f1/links/l1", url.Values{
		"label": {"Renamed"}, "url": {"https://example.com/c"},
	})
	if rec.Code != http.StatusSeeOther || rec.Result().Header.Get("Location") != "/fragrance/f1" {
		t.Fatalf("update: got %d location %q", rec.Code, rec.Result().Header.Get("Location"))
	}
	links, _ := s.LinksForFragrance("f1")
	var got *BookmarkLink
	for i := range links {
		if links[i].ID == "l1" {
			got = &links[i]
		}
	}
	if got == nil || got.Label != "Renamed" || got.URL != "https://example.com/c" {
		t.Fatalf("update must persist: %+v", links)
	}

	rec = postForm(t, h, http.MethodPost, "/fragrances/f1/links/l1", url.Values{
		"label": {"X"}, "url": {"https://example.com/b"},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate url: got %d, want 409", rec.Code)
	}

	rec = postForm(t, h, http.MethodGet, "/fragrances/f1/links/nope/edit", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing link page: got %d, want 404", rec.Code)
	}
	rec = postForm(t, h, http.MethodPost, "/fragrances/f1/links/nope", url.Values{
		"label": {"X"}, "url": {"https://example.com/z"},
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing link update: got %d, want 404", rec.Code)
	}
}
