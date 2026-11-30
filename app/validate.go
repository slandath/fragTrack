package main

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Validation bounds for issue #40: millilitres must be positive and sane.
const (
	minSizeMl = 1
	maxSizeMl = 9999
	// maxAccordsLen caps the optional reference string (e.g. from a
	// 10ML lookup) so a pasted blob cannot bloat the row.
	maxAccordsLen = 500
	// Bounds for the remaining 10ML reference fields (issue #66).
	// Year 0 means unknown; real years must fall in a sane range.
	maxTenMlIDLen    = 200
	minFragranceYear = 1600
	maxFragranceYear = 2100
	maxGenderLen     = 20
	maxFamilyLen     = 100
	maxKeyNotesLen   = 500
	maxCharacterLen  = 2000
)

// validateSize parses a millilitre field strictly: empty, non-numeric,
// zero, negative, and absurd values are all invalid.
func validateSize(raw string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < minSizeMl || n > maxSizeMl {
		return 0, false
	}
	return n, true
}

// validateLinkURL requires a well-formed http/https URL with a host and
// no userinfo (credentials). Blank is allowed (means "skip").
func validateLinkURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", true
	}
	if strings.ContainsAny(trimmed, " \t\n\r") {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return "", false
	}
	return trimmed, true
}

// referenceInfo is the validated 10ML lookup payload copied at pick
// time (issue #66). Year 0 means unknown.
type referenceInfo struct {
	TenMlID   string
	Year      int
	Gender    string
	Family    string
	KeyNotes  string
	Character string
	InfoURL   string
}

// validateReferenceInfo checks the optional 10ML reference fields. All
// are blankable; non-blank values must fit their bounds, the year must
// parse, and the info URL must be a well-formed http(s) URL.
func validateReferenceInfo(r *http.Request) (referenceInfo, []string) {
	var ref referenceInfo
	var errs []string
	ref.TenMlID = strings.TrimSpace(r.FormValue("ten_ml_id"))
	ref.Gender = strings.TrimSpace(r.FormValue("gender"))
	ref.Family = strings.TrimSpace(r.FormValue("family"))
	ref.KeyNotes = strings.TrimSpace(r.FormValue("key_notes"))
	ref.Character = strings.TrimSpace(r.FormValue("character"))
	ref.InfoURL = strings.TrimSpace(r.FormValue("info_url"))
	over := func(s string, n int) bool { return utf8.RuneCountInString(s) > n }
	if over(ref.TenMlID, maxTenMlIDLen) {
		errs = append(errs, "ten_ml_id: must be under 200 characters")
	}
	if over(ref.Gender, maxGenderLen) {
		errs = append(errs, "gender: must be under 20 characters")
	}
	if over(ref.Family, maxFamilyLen) {
		errs = append(errs, "family: must be under 100 characters")
	}
	if over(ref.KeyNotes, maxKeyNotesLen) {
		errs = append(errs, "key_notes: must be under 500 characters")
	}
	if over(ref.Character, maxCharacterLen) {
		errs = append(errs, "character: must be under 2000 characters")
	}
	if rawYear := strings.TrimSpace(r.FormValue("frag_year")); rawYear != "" {
		year, err := strconv.Atoi(rawYear)
		if err != nil || year < minFragranceYear || year > maxFragranceYear {
			errs = append(errs, "frag_year: must be a valid year")
		} else {
			ref.Year = year
		}
	}
	if ref.InfoURL != "" {
		if clean, ok := validateLinkURL(ref.InfoURL); !ok {
			errs = append(errs, "info_url: must be a valid http(s) URL")
		} else {
			ref.InfoURL = clean
		}
	}
	return ref, errs
}

// validateBookmarkForm checks brand, name, size, the optional accords
// and 10ML reference strings, and every label/url pair in the form.
// Pairs arrive as repeated "label" and "url" fields, zipped by
// position; a blank pair is skipped. Unknown fields are ignored.
// Returns the parsed size, the validated reference info, cleaned
// links, and one field-level message per problem.
func validateBookmarkForm(r *http.Request) (sizeMl int, ref referenceInfo, links []BookmarkLink, errs []string) {
	if strings.TrimSpace(r.FormValue("brand")) == "" {
		errs = append(errs, "brand: must not be empty")
	}
	if strings.TrimSpace(r.FormValue("name")) == "" {
		errs = append(errs, "name: must not be empty")
	}
	n, ok := validateSize(r.FormValue("size_ml"))
	if !ok {
		errs = append(errs, "size_ml: must be between 1 and 9999 ml")
	} else {
		sizeMl = n
	}
	if utf8.RuneCountInString(strings.TrimSpace(r.FormValue("accords"))) > maxAccordsLen {
		errs = append(errs, "accords: must be under 500 characters")
	}
	ref, refErrs := validateReferenceInfo(r)
	errs = append(errs, refErrs...)
	labels := r.Form["label"]
	urls := r.Form["url"]
	for i := range urls {
		var label string
		if i < len(labels) {
			label = labels[i]
		}
		rawURL := urls[i]
		if strings.TrimSpace(label) == "" && strings.TrimSpace(rawURL) == "" {
			continue
		}
		if strings.TrimSpace(label) == "" {
			errs = append(errs, "label: must not be empty")
			continue
		}
		clean, ok := validateLinkURL(rawURL)
		if !ok || clean == "" {
			errs = append(errs, "url: must be a valid http(s) URL")
			continue
		}
		links = append(links, BookmarkLink{
			ID:    newID(),
			Label: strings.TrimSpace(label),
			URL:   clean,
		})
	}
	return sizeMl, ref, links, errs
}
