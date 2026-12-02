package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Gallery = factory.New(func(fake *factory.Faker) models.Gallery {
	return models.Gallery{Name: fake.Sentence()}
}).For("user", User)
