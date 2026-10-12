package model

import (
	"database/sql"

	"github.com/google/uuid"
)

// Section represents a named component of a recipe (e.g. "Dough", "Toppings", "Sauce").
type Section struct {
	Title string   `json:"title,omitempty"`
	Items []string `json:"items"`
}

type Status string

const (
	StatusQueued     Status = "queued"
	StatusProcessing Status = "processing"
	StatusReady      Status = "ready"
	StatusFailed     Status = "failed"
)

type SourceType string

const (
	SourceInstagram SourceType = "instagram"
	SourceYouTube   SourceType = "youtube"
	SourceFacebook  SourceType = "facebook"
	SourceBlog      SourceType = "blog"
	SourcePhoto     SourceType = "photo"
)

type Recipe struct {
	ID            uuid.UUID      `db:"id"`
	URL           string         `db:"url"`
	NormalizedURL string         `db:"normalized_url"`
	Status        Status         `db:"status"`
	SourceType    SourceType     `db:"source_type"`
	Title         sql.NullString `db:"title"`
	Summary       sql.NullString `db:"summary"`
	ImageURL      sql.NullString `db:"image_url"`
	Ingredients   []byte         `db:"ingredients"` // JSONB []string
	Steps         []byte         `db:"steps"`        // JSONB []string
	SiteName      sql.NullString `db:"site_name"`
	ExtractedAt   sql.NullString `db:"extracted_at"`
	ErrorMessage  sql.NullString `db:"error_message"`
	Pinned        bool           `db:"pinned"`
	CreatedAt     string         `db:"created_at"`
	UpdatedAt     string         `db:"updated_at"`
}

func (r Recipe) IsTerminal() bool {
	return r.Status == StatusReady || r.Status == StatusFailed
}

func (r Recipe) IsPending() bool {
	return r.Status == StatusQueued || r.Status == StatusProcessing
}

func (r Recipe) IsFailed() bool {
	return r.Status == StatusFailed
}

func (r Recipe) IsReady() bool {
	return r.Status == StatusReady
}

func (r Recipe) IsQueued() bool {
	return r.Status == StatusQueued
}
