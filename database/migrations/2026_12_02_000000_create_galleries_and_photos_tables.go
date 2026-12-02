package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGalleriesAndPhotosTables(ctx context.Context) error {
	err := schema.Create(ctx, "galleries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("description").Nullable()
		table.BigInteger("cover_photo_id").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "photos", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("gallery_id").Constrained().CascadeOnDelete()
		table.String("path")
		table.String("thumbnail_path").Nullable()
		table.String("original_name")
		table.String("caption").Length(500).Nullable()
		table.Integer("width").Nullable()
		table.Integer("height").Nullable()
		table.BigInteger("size")
		table.Boolean("thumbnail_failed").Default(false)
		table.Timestamps()

		table.Index("gallery_id", "created_at")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "galleries", func(table *schema.Blueprint) {
		table.Foreign("cover_photo_id").References("photos", "id").NullOnDelete()
	})
}
