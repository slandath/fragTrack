package main

const schemaVersion = 3

type Fragrance struct {
	ID     string
	Brand  string
	Name   string
	SizeMl int
	Owned  bool
	// Accords is optional reference data (e.g. from a 10ML lookup),
	// stored as a plain comma-separated string for display.
	Accords string
}

// BookmarkLink is a freeform purchase bookmark: a user-supplied label
// plus any URL. Price scraping is gone; rows are click-through links.
type BookmarkLink struct {
	ID          string
	FragranceID string
	Label       string
	URL         string
}
