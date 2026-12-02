package galleries

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

const (
	photosPerPage   = 48
	maxPhotoUpdates = 200
)

type NewGallery struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

func (f *NewGallery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(2000)),
	)
}

type EditGallery struct {
	Name         validation.Sometimes[string]  `json:"name"`
	Description  validation.Sometimes[*string] `json:"description"`
	CoverPhotoID validation.Sometimes[*int64]  `json:"cover_photo_id"`
}

func (f *EditGallery) Rules(r *web.Request) (validation.Rules, error) {
	galleryID, err := r.PathInt("gallery")
	if err != nil {
		return validation.Rules{}, err
	}

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(2000)),
		rule.Field(&f.CoverPhotoID, model.Exists[models.Photo]().Where("gallery_id", galleryID)),
	), nil
}

type PhotoUpdates struct {
	After int64  `json:"after"`
	IDs   string `json:"ids"`
}

func Index(r *web.Request) *web.Response {
	galleries, err := model.Query[models.Gallery]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		With("cover_photo").
		WithQuery("photos", func(photos *model.Builder[models.Photo]) *model.Builder[models.Photo] {
			return newestFirst(photos).Limit(1)
		}).
		WithCount("photos").
		Latest("created_at").
		Latest("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Galleries/Index", inertia.Props{"galleries": galleries})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewGallery]()
	if err != nil {
		return web.Fail(err)
	}

	gallery := models.Gallery{
		UserID:      models.CurrentUser(r).ID,
		Name:        form.Name,
		Description: form.Description,
	}
	if err := model.Create(r, &gallery); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Gallery created.")

	return web.RedirectRoute("galleries.show", "gallery", &gallery)
}

func Show(r *web.Request) *web.Response {
	gallery, err := model.FromRoute[models.Gallery](r, "gallery")
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.ViewGallery(&gallery)); err != nil {
		return web.Fail(err)
	}

	updates, err := r.Query[PhotoUpdates]()
	if err != nil {
		return web.Fail(err)
	}

	photos := model.Query[models.Photo]().WhereEq("gallery_id", gallery.ID)

	return inertia.Render("Galleries/Show", inertia.Props{
		"gallery":     gallery,
		"photo_count": inertia.Lazy(photos.Count),
		"photos": inertia.Scroll(func(ctx context.Context) (any, error) {
			return newestFirst(photos).CursorPaginate(ctx, r.Page(photosPerPage))
		}),
		"photo_updates": inertia.Optional(updatedPhotos(photos, updates).Get),
	})
}

func Update(r *web.Request) *web.Response {
	gallery, err := model.FromRoute[models.Gallery](r, "gallery")
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.UpdateGallery(&gallery)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[EditGallery]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &gallery, db.Values{
		"name":           form.Name,
		"description":    form.Description,
		"cover_photo_id": form.CoverPhotoID,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	gallery, err := model.FromRoute[models.Gallery](r, "gallery")
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.DeleteGallery(&gallery)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &gallery); err != nil {
		return web.Fail(err)
	}

	if err := storage.DeleteDirectory(r, gallery.Directory()); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Gallery deleted.")

	return web.RedirectRoute("home")
}

func newestFirst(photos *model.Builder[models.Photo]) *model.Builder[models.Photo] {
	return photos.Latest("created_at").Latest("id")
}

// updatedPhotos finds photos uploaded after the newest one the page has, plus the ones it asks about by ID.
func updatedPhotos(photos *model.Builder[models.Photo], updates PhotoUpdates) *model.Builder[models.Photo] {
	var ids []int64
	for id := range strings.SplitSeq(updates.IDs, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64); err == nil && len(ids) < maxPhotoUpdates {
			ids = append(ids, id)
		}
	}

	return newestFirst(photos).
		WhereGroup(func(q *model.Builder[models.Photo]) *model.Builder[models.Photo] {
			return q.WhereIn("id", ids).OrWhereGt("id", updates.After)
		}).
		Limit(maxPhotoUpdates)
}
