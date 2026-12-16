package models

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

type Gallery struct {
	model.Model

	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	Name         string    `json:"name"`
	Description  *string   `json:"description"`
	CoverPhotoID *int64    `json:"cover_photo_id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	User        *User   `json:"user,omitzero" model:"belongs_to"`
	Photos      []Photo `json:"photos,omitzero" model:"has_many"`
	CoverPhoto  *Photo  `json:"cover_photo,omitzero" model:"belongs_to"`
	PhotosCount *int    `json:"photos_count,omitzero" model:"count"`
}

func (g *Gallery) Directory() string {
	return fmt.Sprintf("galleries/%d", g.ID)
}

func ViewGallery(gallery *Gallery) auth.Ability[User] {
	return ownsGallery(gallery)
}

func UpdateGallery(gallery *Gallery) auth.Ability[User] {
	return ownsGallery(gallery)
}

func DeleteGallery(gallery *Gallery) auth.Ability[User] {
	return ownsGallery(gallery)
}

func ownsGallery(gallery *Gallery) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.ID != gallery.UserID {
			return auth.DenyAsNotFound()
		}

		return nil
	}
}
