package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Photo = factory.New(func(fake *factory.Faker) models.Photo {
	name := fake.UUID() + ".jpg"

	return models.Photo{
		Path:         "galleries/photos/" + name,
		OriginalName: name,
		Size:         1024,
	}
}).For("gallery", Gallery)
