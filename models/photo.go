package models

import (
	"fmt"
	"time"

	"go.laravel.com/model"
)

type Photo struct {
	model.Model

	ID              int64     `json:"id"`
	GalleryID       int64     `json:"gallery_id"`
	Path            string    `json:"-"`
	ThumbnailPath   *string   `json:"-"`
	OriginalName    string    `json:"original_name"`
	Caption         *string   `json:"caption"`
	Width           *int      `json:"width"`
	Height          *int      `json:"height"`
	Size            int64     `json:"size"`
	ThumbnailFailed bool      `json:"thumbnail_failed" db:",default"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	Gallery *Gallery `json:"gallery,omitzero" model:"belongs_to"`
}

func (p *Photo) ThumbnailDestination() string {
	return fmt.Sprintf("galleries/%d/thumbnails/%d.jpg", p.GalleryID, p.ID)
}
