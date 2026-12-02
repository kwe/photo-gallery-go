package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestGuestsAreSentToTheLoginPage(t *testing.T) {
	client := tests.New(t)
	gallery := client.Create(factories.Gallery)

	client.Get("/galleries").AssertRedirect("/login")
	client.Get(galleryURL(gallery)).AssertRedirect("/login")
	client.Post("/galleries", url.Values{"name": {"Holiday"}}).AssertRedirect("/login")

	client.AssertDatabaseCount("galleries", 1)
}

func TestNewUsersHaveNoGalleries(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/galleries").
		AssertInertia("Galleries/Index").
		AssertProp("galleries", []models.Gallery{}).
		AssertProp("auth.user.id", user.ID).
		AssertPropMissing("auth.user.password")
}

func TestUsersOnlySeeTheirOwnGalleries(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Create(factories.Gallery.For("user", user), func(g *models.Gallery) { g.Name = "Mine" })
	client.Create(factories.Gallery, func(g *models.Gallery) { g.Name = "Someone else's" })

	client.ActingAs(&user).Get("/galleries").
		AssertInertia("Galleries/Index").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("galleries", 1) }).
		AssertProp("galleries.0.name", "Mine").
		AssertProp("galleries.0.photos", []models.Photo{}).
		AssertProp("galleries.0.photos_count", 0)
}

func TestGalleryCardsShowTheCoverAndTheNewestPhoto(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photos := client.CreateMany(3, factories.Photo.For("gallery", gallery))
	setCover(t, client, &gallery, photos[0])

	client.ActingAs(&user).Get("/galleries").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("galleries.0.photos", 1) }).
		AssertProp("galleries.0.photos.0.id", photos[2].ID).
		AssertProp("galleries.0.cover_photo.id", photos[0].ID).
		AssertProp("galleries.0.photos_count", 3)
}

func TestUsersCanCreateAGallery(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	response := client.ActingAs(&user).
		Post("/galleries", url.Values{"name": {"Lisbon"}, "description": {"Tiles and trams."}})

	gallery, err := model.Query[models.Gallery]().WhereEq("user_id", user.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	response.AssertRedirect(galleryURL(gallery))
	client.AssertDatabaseHas("galleries", db.Values{
		"id":          gallery.ID,
		"name":        "Lisbon",
		"description": "Tiles and trams.",
	})
}

func TestAGalleryNeedsAName(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Post("/galleries", url.Values{"name": {""}}).AssertInvalid("name")

	client.AssertDatabaseCount("galleries", 0)
}

func TestOwnersCanViewAGalleryWithItsPhotos(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	client.CreateMany(2, factories.Photo.For("gallery", gallery))

	client.ActingAs(&user).Get(galleryURL(gallery)).
		AssertInertia("Galleries/Show").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("photos.data", 2) }).
		AssertProp("gallery.id", gallery.ID).
		AssertProp("photo_count", 2).
		AssertProp("photos.data.0.width", nil).
		AssertPropMissing("photos.data.0.path").
		AssertPropMissing("photos.data.0.thumbnail_path").
		AssertPropMissing("photo_updates")
}

func TestAnEmptyGalleryHasAnEmptyListOfPhotos(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))

	client.ActingAs(&user).Get(galleryURL(gallery)).
		AssertProp("photo_count", 0).
		AssertProp("photos.data", []models.Photo{})
}

func TestAGalleryLoadsItsPhotosAPageAtATime(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photos := client.CreateMany(50, factories.Photo.For("gallery", gallery))

	first := client.ActingAs(&user).Get(galleryURL(gallery)).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("photos.data", 48) }).
		AssertProp("photo_count", 50).
		AssertProp("photos.data.0.id", photos[49].ID)

	cursor := url.Values{"cursor": {first.Prop[string]("photos.next_cursor")}}

	client.ActingAs(&user).Get(galleryURL(gallery)+"?"+cursor.Encode()).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("photos.data", 2) }).
		AssertProp("photos.data.1.id", photos[0].ID).
		AssertProp("photos.next_cursor", nil)
}

func TestPhotoUpdatesReturnNewPhotosAndTheOnesAskedAbout(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	watched := client.Create(factories.Photo.For("gallery", gallery))
	unchanged := client.Create(factories.Photo.For("gallery", gallery))
	uploaded := client.Create(factories.Photo.For("gallery", gallery))
	elsewhere := client.Create(factories.Photo)

	client.ActingAs(&user).
		Get(fmt.Sprintf("%s?after=%d&ids=%d,%d", galleryURL(gallery), unchanged.ID, watched.ID, elsewhere.ID)).
		ReloadOnly("photo_updates").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("photo_updates", 2) }).
		AssertProp("photo_updates.0.id", uploaded.ID).
		AssertProp("photo_updates.1.id", watched.ID).
		AssertPropMissing("photos")
}

func TestOtherUsersCannotSeeOrChangeAGallery(t *testing.T) {
	client := tests.New(t)
	intruder := client.Create(factories.User)
	gallery := client.Create(factories.Gallery, func(g *models.Gallery) { g.Name = "Private" })

	client.ActingAs(&intruder).Get(galleryURL(gallery)).AssertNotFound()
	client.ActingAs(&intruder).Patch(galleryURL(gallery), url.Values{"name": {"Hijacked"}}).AssertNotFound()
	client.ActingAs(&intruder).Patch(galleryURL(gallery), url.Values{"name": {""}}).AssertNotFound()
	client.ActingAs(&intruder).Delete(galleryURL(gallery)).AssertNotFound()

	client.AssertDatabaseHas("galleries", db.Values{"id": gallery.ID, "name": "Private"})
}

func TestOwnersCanRenameAGallery(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user), func(g *models.Gallery) {
		g.Description = new("Keep me")
	})

	client.ActingAs(&user).From(galleryURL(gallery)).
		Patch(galleryURL(gallery), url.Values{"name": {"Renamed"}}).
		AssertRedirect(galleryURL(gallery))

	client.AssertDatabaseHas("galleries", db.Values{
		"id":          gallery.ID,
		"name":        "Renamed",
		"description": "Keep me",
	})
}

func TestOwnersCanChooseACoverPhotoFromTheGallery(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photo := client.Create(factories.Photo.For("gallery", gallery))

	client.ActingAs(&user).From(galleryURL(gallery)).
		PatchJSON(galleryURL(gallery), map[string]any{"cover_photo_id": photo.ID}).
		AssertRedirect(galleryURL(gallery))
	client.AssertDatabaseHas("galleries", db.Values{
		"id":             gallery.ID,
		"name":           gallery.Name,
		"cover_photo_id": photo.ID,
	})

	client.ActingAs(&user).From(galleryURL(gallery)).
		PatchJSON(galleryURL(gallery), map[string]any{"cover_photo_id": nil}).
		AssertRedirect(galleryURL(gallery))
	client.AssertDatabaseHas("galleries", db.Values{"id": gallery.ID, "cover_photo_id": nil})
}

func TestACoverPhotoMustBelongToTheGallery(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	elsewhere := client.Create(factories.Gallery.For("user", user))
	photo := client.Create(factories.Photo.For("gallery", elsewhere))

	client.ActingAs(&user).
		PatchJSON(galleryURL(gallery), map[string]any{"cover_photo_id": photo.ID}).
		AssertInvalid("cover_photo_id")
}

func TestDeletingAGalleryRemovesItsPhotosAndFiles(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	original := gallery.Directory() + "/beach.jpg"
	thumbnail := gallery.Directory() + "/thumbnails/1.jpg"
	putFile(t, client, original, "original")
	putFile(t, client, thumbnail, "thumbnail")
	photo := client.Create(factories.Photo.For("gallery", gallery), func(p *models.Photo) { p.Path = original })
	setCover(t, client, &gallery, photo)

	client.ActingAs(&user).Delete(galleryURL(gallery)).AssertRedirect("/galleries")

	client.AssertModelMissing(&gallery)
	client.AssertModelMissing(&photo)
	client.Disk("local").AssertMissing(original).AssertMissing(thumbnail)
}

func TestAnEmptyGalleryCanBeDeleted(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))

	client.ActingAs(&user).Delete(galleryURL(gallery)).AssertRedirect("/galleries")

	client.AssertModelMissing(&gallery)
}

func galleryURL(gallery models.Gallery) string {
	return fmt.Sprintf("/galleries/%d", gallery.ID)
}

func setCover(t *testing.T, client *laraveltest.Client, gallery *models.Gallery, photo models.Photo) {
	t.Helper()

	if err := model.Update(client.Context(), gallery, db.Values{"cover_photo_id": photo.ID}); err != nil {
		t.Fatal(err)
	}
}

func putFile(t *testing.T, client *laraveltest.Client, path, contents string) {
	t.Helper()

	if err := storage.Put(client.Context(), path, []byte(contents)); err != nil {
		t.Fatal(err)
	}
}
