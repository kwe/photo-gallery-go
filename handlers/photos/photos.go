package photos

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
)

const maxNameLength = 255

type UploadPhoto struct {
	Photo *web.Upload `json:"photo"`
}

func (f *UploadPhoto) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Photo, rule.Required, rule.Image, rule.Max(20480)),
	)
}

type EditPhoto struct {
	Caption *string `json:"caption"`
}

func (f *EditPhoto) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Caption, rule.Max(500)),
	)
}

func Store(r *web.Request) *web.Response {
	gallery, err := editableGallery(r)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UploadPhoto]()
	if err != nil {
		return web.Fail(err)
	}

	path, err := form.Photo.Store(r, storage.From(r), gallery.Directory())
	if err != nil {
		return web.Fail(err)
	}

	photo := models.Photo{
		GalleryID:    gallery.ID,
		Path:         path,
		OriginalName: originalName(form.Photo),
		Size:         form.Photo.Size,
	}
	if err := model.Create(r, &photo); err != nil {
		return web.Fail(err)
	}

	if _, err := queue.Dispatch(r, jobs.GeneratePhotoThumbnail{Photo: photo}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func Update(r *web.Request) *web.Response {
	gallery, err := editableGallery(r)
	if err != nil {
		return web.Fail(err)
	}

	photo, err := model.Related[models.Photo](&gallery, "photos").FromRoute(r, "photo")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[EditPhoto]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &photo, db.Values{"caption": form.Caption}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	gallery, err := editableGallery(r)
	if err != nil {
		return web.Fail(err)
	}

	photo, err := model.Related[models.Photo](&gallery, "photos").FromRoute(r, "photo")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &photo); err != nil {
		return web.Fail(err)
	}

	if err := storage.Delete(r, photo.Path); err != nil {
		return web.Fail(err)
	}

	if photo.ThumbnailPath != nil {
		if err := storage.Delete(r, *photo.ThumbnailPath); err != nil {
			return web.Fail(err)
		}
	}

	return web.Back()
}

func editableGallery(r *web.Request) (models.Gallery, error) {
	gallery, err := model.FromRoute[models.Gallery](r, "gallery")
	if err != nil {
		return gallery, err
	}

	return gallery, auth.Authorize(r, models.UpdateGallery(&gallery))
}

func originalName(upload *web.Upload) string {
	name := []rune(upload.Name)

	return string(name[:min(len(name), maxNameLength)])
}
