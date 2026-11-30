package main

const schemaVersion = 4

type Fragrance struct {
	ID     string
	Brand  string
	Name   string
	SizeMl int
	Owned  bool
	// Accords is optional reference data (e.g. from a 10ML lookup),
	// stored as a plain comma-separated string for display.
	Accords string
	// The remaining fields are the rest of the 10ML lookup payload
	// copied at pick time (issue #66). All are display-only reference
	// data: Year 0 means unknown, empty strings mean unset.
	TenMlID  string
	Year     int
	Gender   string
	Family   string
	KeyNotes string
	// Character is the one-paragraph editorial blurb from 10ML.
	Character string
	// InfoURL is the 10ML "try it" link for this match, if any.
	InfoURL string
}

// BookmarkLink is a freeform purchase bookmark: a user-supplied label
// plus any URL. Price scraping is gone; rows are click-through links.
type BookmarkLink struct {
	ID          string
	FragranceID string
	Label       string
	URL         string
}
