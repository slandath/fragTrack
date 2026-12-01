package main

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"
)

type server struct {
	store Store
	tpl   *template.Template
}

func newServer(store Store, tpl *template.Template) *server {
	return &server{store: store, tpl: tpl}
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /", s.listPage)
	mux.HandleFunc("GET /add", s.addPage)
	mux.HandleFunc("GET /buy", s.buyPage)
	mux.HandleFunc("GET /fragrance/{id}", s.detailPage)
	mux.HandleFunc("POST /fragrances", s.createFragrance)
	mux.HandleFunc("POST /fragrances/{id}/edit", s.editFragrance)
	mux.HandleFunc("POST /fragrances/{id}/delete", s.deleteFragrance)
	mux.HandleFunc("POST /fragrances/{id}/links", s.addLink)
	mux.HandleFunc("POST /fragrances/{id}/links/{linkID}/delete", s.deleteLink)
	return mux
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func (s *server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "render page", http.StatusInternalServerError)
	}
}

type listData struct {
	Fragrances []Fragrance
}

func (s *server) listPage(w http.ResponseWriter, r *http.Request) {
	owned, err := parseOwnedParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	fragrances, err := s.store.ListFragrances(owned)
	if err != nil {
		http.Error(w, "list fragrances", http.StatusInternalServerError)
		return
	}
	s.render(w, "list", listData{Fragrances: fragrances})
}

// addPage renders the dedicated add-fragrance form: 10ML search input
// on top, visible basic inputs, and a collapsed manual-details section
// for hand-entering reference data when the lookup fails or finds
// nothing (issue #70).
func (s *server) addPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "add", nil)
}

type buyRow struct {
	Fragrance Fragrance
	Links     []BookmarkLink
}

type buyData struct {
	Rows []buyRow
}

func (s *server) buyPage(w http.ResponseWriter, r *http.Request) {
	owned := false
	fragrances, err := s.store.ListFragrances(&owned)
	if err != nil {
		http.Error(w, "list fragrances", http.StatusInternalServerError)
		return
	}
	var data buyData
	for _, f := range fragrances {
		links, err := s.store.LinksForFragrance(f.ID)
		if err != nil {
			http.Error(w, "list links", http.StatusInternalServerError)
			return
		}
		data.Rows = append(data.Rows, buyRow{Fragrance: f, Links: links})
	}
	s.render(w, "buy", data)
}

type detailData struct {
	Fragrance Fragrance
	Links     []BookmarkLink
}

func (s *server) detailPage(w http.ResponseWriter, r *http.Request) {
	f, err := s.store.GetFragrance(r.PathValue("id"))
	if err != nil {
		http.Error(w, "get fragrance", http.StatusInternalServerError)
		return
	}
	if f == nil {
		http.NotFound(w, r)
		return
	}
	links, err := s.store.LinksForFragrance(f.ID)
	if err != nil {
		http.Error(w, "list links", http.StatusInternalServerError)
		return
	}
	s.render(w, "detail", detailData{Fragrance: *f, Links: links})
}

func writeValidationErrors(w http.ResponseWriter, errs []string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte("invalid submission: " + strings.Join(errs, "; ")))
}

func (s *server) createFragrance(w http.ResponseWriter, r *http.Request) {
	sizeMl, ref, links, errs := validateBookmarkForm(r)
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}
	links = dedupeLinks(links)
	if len(links) != linkCount(r) {
		http.Error(w, "duplicate url in submission", http.StatusConflict)
		return
	}
	f := Fragrance{
		ID:        newID(),
		Brand:     strings.TrimSpace(r.FormValue("brand")),
		Name:      strings.TrimSpace(r.FormValue("name")),
		SizeMl:    sizeMl,
		Owned:     r.FormValue("owned") == "true",
		Accords:   strings.TrimSpace(r.FormValue("accords")),
		TenMlID:   ref.TenMlID,
		Year:      ref.Year,
		Gender:    ref.Gender,
		Family:    ref.Family,
		KeyNotes:  ref.KeyNotes,
		Character: ref.Character,
		InfoURL:   ref.InfoURL,
	}
	if err := s.store.CreateFragrance(f, links); err != nil {
		http.Error(w, "create fragrance", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/buy?owned=false", http.StatusSeeOther)
}

func (s *server) editFragrance(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	f, err := s.store.GetFragrance(id)
	if err != nil {
		http.Error(w, "get fragrance", http.StatusInternalServerError)
		return
	}
	if f == nil {
		http.NotFound(w, r)
		return
	}
	// The edit form carries no links; bookmarks are managed from the
	// detail and buy views. Validate the fragrance fields only.
	brand := strings.TrimSpace(r.FormValue("brand"))
	name := strings.TrimSpace(r.FormValue("name"))
	size, sizeOK := validateSize(r.FormValue("size_ml"))
	var fieldErrs []string
	if brand == "" {
		fieldErrs = append(fieldErrs, "brand: must not be empty")
	}
	if name == "" {
		fieldErrs = append(fieldErrs, "name: must not be empty")
	}
	if !sizeOK {
		fieldErrs = append(fieldErrs, "size_ml: must be between 1 and 9999 ml")
	}
	if len(fieldErrs) > 0 {
		writeValidationErrors(w, fieldErrs)
		return
	}
	// A rename or rebrand orphans the 10ML reference copy: clear it so
	// the fragrance never shows another fragrance's data (issue #66).
	// The edit form carries no reference fields; the data can only be
	// refreshed by deleting and re-adding via a new lookup pick.
	if brand != f.Brand || name != f.Name {
		f.Accords = ""
		f.TenMlID = ""
		f.Year = 0
		f.Gender = ""
		f.Family = ""
		f.KeyNotes = ""
		f.Character = ""
		f.InfoURL = ""
	}
	f.Brand = brand
	f.Name = name
	f.SizeMl = size
	f.Owned = r.FormValue("owned") == "true"
	if err := s.store.UpdateFragrance(*f); err != nil {
		http.Error(w, "update fragrance", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// linkCount counts the non-blank URL pairs in one submission.
func linkCount(r *http.Request) int {
	n := 0
	for _, u := range r.Form["url"] {
		if strings.TrimSpace(u) != "" {
			n++
		}
	}
	return n
}

// dedupeLinks drops exact-URL repeats within one submission, keeping the
// first label for each URL.
func dedupeLinks(links []BookmarkLink) []BookmarkLink {
	seen := map[string]bool{}
	var out []BookmarkLink
	for _, l := range links {
		if seen[l.URL] {
			continue
		}
		seen[l.URL] = true
		out = append(out, l)
	}
	return out
}

// addLink saves one bookmark. An exact-URL duplicate is a 409, not a
// replacement: bookmarks are never silently overwritten.
func (s *server) addLink(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	label := strings.TrimSpace(r.FormValue("label"))
	rawURL := r.FormValue("url")
	if label == "" || strings.TrimSpace(rawURL) == "" {
		http.Error(w, "label and url are required", http.StatusBadRequest)
		return
	}
	clean, ok := validateLinkURL(rawURL)
	if !ok {
		http.Error(w, "url: must be a valid http(s) URL", http.StatusBadRequest)
		return
	}
	f, err := s.store.GetFragrance(id)
	if err != nil {
		http.Error(w, "get fragrance", http.StatusInternalServerError)
		return
	}
	if f == nil {
		http.NotFound(w, r)
		return
	}
	link := BookmarkLink{ID: newID(), Label: label, URL: clean}
	if err := s.store.AddLink(id, link); err != nil {
		if errors.Is(err, ErrDuplicateURL) {
			http.Error(w, "url already saved for this fragrance", http.StatusConflict)
			return
		}
		http.Error(w, "add link", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/buy", http.StatusSeeOther)
}

// deleteLink removes one bookmark. Removing the last link is fine; the
// fragrance remains with no links.
func (s *server) deleteLink(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteLink(r.PathValue("linkID")); err != nil {
		http.Error(w, "delete link", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/buy", http.StatusSeeOther)
}

func (s *server) deleteFragrance(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteFragrance(r.PathValue("id")); err != nil {
		http.Error(w, "delete fragrance", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
