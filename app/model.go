package main

const schemaVersion = 2

type Fragrance struct {
	ID     string
	Brand  string
	Name   string
	SizeMl int
	Owned  bool
}

// BookmarkLink is a freeform purchase bookmark: a user-supplied label
// plus any URL. Price scraping is gone; rows are click-through links.
type BookmarkLink struct {
	ID          string
	FragranceID string
	Label       string
	URL         string
}
