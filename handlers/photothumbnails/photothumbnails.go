package photothumbnails

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/models"
)

func Show(r *web.Request) *web.Response {
	gallery, err := model.FromRoute[models.Gallery](r, "gallery")
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.ViewGallery(&gallery)); err != nil {
		return web.Fail(err)
	}

	photo, err := model.Related[models.Photo](&gallery, "photos").FromRoute(r, "photo")
	if err != nil {
		return web.Fail(err)
	}

	path := photo.Path
	if photo.ThumbnailPath != nil {
		path = *photo.ThumbnailPath
	}

	return web.DiskFile(storage.From(r), path)
}
