package jobs

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/models"
)

const maxSourceBytes = 25 << 20

type GeneratePhotoThumbnail struct {
	Photo models.Photo `queue:"model"`
}

func (GeneratePhotoThumbnail) JobOptions() queue.Options {
	return queue.Options{Tries: 3}
}

func (j GeneratePhotoThumbnail) Handle(ctx context.Context) error {
	source, err := storage.GetWithLimit(ctx, j.Photo.Path, maxSourceBytes)
	if err != nil {
		return err
	}

	thumbnail, err := renderThumbnail(source)
	if err != nil {
		return err
	}

	destination := j.Photo.ThumbnailDestination()
	if err := storage.Put(ctx, destination, thumbnail.jpeg); err != nil {
		return err
	}

	return model.Update(ctx, &j.Photo, db.Values{
		"thumbnail_path":   destination,
		"width":            thumbnail.width,
		"height":           thumbnail.height,
		"thumbnail_failed": false,
	})
}

func (j GeneratePhotoThumbnail) Failed(ctx context.Context, _ error) error {
	return model.Update(ctx, &j.Photo, db.Values{"thumbnail_failed": true})
}
