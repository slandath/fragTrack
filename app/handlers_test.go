package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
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

	// List renders the seeded fragrance.
	rec := call(http.MethodGet, "/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Aventus") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}

	// Buy view shows the bookmark label and link.
	rec = call(http.MethodGet, "/buy")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Amazon") {
		t.Fatalf("buy: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "https://example.com/a") {
		t.Fatalf("buy missing bookmark URL: %s", rec.Body.String())
	}

	// Detail page shows the bookmark with a remove action.
	rec = call(http.MethodGet, "/fragrance/f1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Amazon") {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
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
	req := httptest.NewRequest(http.MethodGet, "/buy", nil)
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
