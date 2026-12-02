package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

func TestOwnersCanUploadAPhoto(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	queued := queuetest.New(client)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))

	client.ActingAs(&user).From(galleryURL(gallery)).
		Upload(galleryURL(gallery)+"/photos", nil, webtest.FakeImage("photo", "sunset.png", 640, 480)).
		AssertRedirect(galleryURL(gallery))

	photo := onlyPhoto(t, client, gallery)
	if photo.OriginalName != "sunset.png" {
		t.Errorf("original name = %q", photo.OriginalName)
	}
	if !strings.HasPrefix(photo.Path, gallery.Directory()+"/") || !strings.HasSuffix(photo.Path, ".png") {
		t.Errorf("path = %q, want a .png in %s", photo.Path, gallery.Directory())
	}

	client.Disk("local").AssertExists(photo.Path)
	queued.AssertPushed(func(job queuetest.Job[jobs.GeneratePhotoThumbnail]) bool {
		return job.Job.Photo.ID == photo.ID
	})
}

func TestUploadedPhotosGetAThumbnail(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))

	client.ActingAs(&user).From(galleryURL(gallery)).
		Upload(galleryURL(gallery)+"/photos", nil, webtest.FakeImage("photo", "wide.png", 1600, 900)).
		AssertRedirect(galleryURL(gallery))

	photo := onlyPhoto(t, client, gallery)
	client.AssertDatabaseHas("photos", db.Values{"id": photo.ID, "width": 1600, "height": 900})
	client.Disk("local").AssertExists(photo.ThumbnailDestination())
}

func TestOnlyImagesMayBeUploaded(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))

	client.ActingAs(&user).
		Upload(galleryURL(gallery)+"/photos", nil, webtest.File{
			Field:   "photo",
			Name:    "notes.png",
			Content: []byte("not an image"),
		}).
		AssertInvalid("photo")

	client.AssertDatabaseCount("photos", 0)
}

func TestPhotosMayBeUpTo20Megabytes(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	queuetest.New(client)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))

	allowed := webtest.FakeImage("photo", "large.png", 10, 10)
	allowed.Content = append(allowed.Content, make([]byte, 20<<20-len(allowed.Content))...)
	client.ActingAs(&user).Upload(galleryURL(gallery)+"/photos", nil, allowed).AssertValid()

	tooLarge := webtest.FakeImage("photo", "larger.png", 10, 10)
	tooLarge.Content = append(tooLarge.Content, make([]byte, 21<<20)...)
	client.ActingAs(&user).Upload(galleryURL(gallery)+"/photos", nil, tooLarge).AssertInvalid("photo")

	client.AssertDatabaseCount("photos", 1)
}

func TestNobodyElseCanUploadToAGallery(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	intruder := client.Create(factories.User)
	gallery := client.Create(factories.Gallery)
	upload := webtest.FakeImage("photo", "a.png", 10, 10)

	client.Upload(galleryURL(gallery)+"/photos", nil, upload).AssertRedirect("/login")
	client.ActingAs(&intruder).Upload(galleryURL(gallery)+"/photos", nil, upload).AssertNotFound()

	client.AssertDatabaseCount("photos", 0)
}

func TestOwnersCanCaptionAPhoto(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photo := client.Create(factories.Photo.For("gallery", gallery))

	client.ActingAs(&user).Patch(photoURL(photo), url.Values{"caption": {"Golden hour"}}).AssertValid()
	client.AssertDatabaseHas("photos", db.Values{"id": photo.ID, "caption": "Golden hour"})

	client.ActingAs(&user).Patch(photoURL(photo), url.Values{"caption": {""}}).AssertValid()
	client.AssertDatabaseHas("photos", db.Values{"id": photo.ID, "caption": nil})
}

func TestOtherUsersCannotCaptionOrDeleteAPhoto(t *testing.T) {
	client := tests.New(t)
	intruder := client.Create(factories.User)
	photo := client.Create(factories.Photo)

	client.ActingAs(&intruder).Patch(photoURL(photo), url.Values{"caption": {"Mine now"}}).AssertNotFound()
	client.ActingAs(&intruder).Delete(photoURL(photo)).AssertNotFound()

	client.AssertDatabaseHas("photos", db.Values{"id": photo.ID, "caption": nil})
}

func TestAPhotoIsOnlyFoundThroughItsOwnGallery(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	ownGallery := client.Create(factories.Gallery.For("user", user))
	someoneElses := client.Create(factories.Photo)
	path := fmt.Sprintf("%s/photos/%d", galleryURL(ownGallery), someoneElses.ID)

	client.ActingAs(&user).Get(path + "/file").AssertNotFound()
	client.ActingAs(&user).Get(path + "/thumbnail").AssertNotFound()
	client.ActingAs(&user).Patch(path, url.Values{"caption": {"Mine now"}}).AssertNotFound()
	client.ActingAs(&user).Delete(path).AssertNotFound()

	client.AssertDatabaseHas("photos", db.Values{"id": someoneElses.ID, "caption": nil})
}

func TestDeletingAPhotoRemovesItsFiles(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photo := client.Create(factories.Photo.For("gallery", gallery), withFiles)
	setCover(t, client, &gallery, photo)
	putFile(t, client, photo.Path, "original")
	putFile(t, client, *photo.ThumbnailPath, "thumbnail")

	client.ActingAs(&user).From(galleryURL(gallery)).Delete(photoURL(photo)).AssertRedirect(galleryURL(gallery))

	client.AssertModelMissing(&photo)
	client.Disk("local").AssertMissing(photo.Path).AssertMissing(*photo.ThumbnailPath)
	client.AssertDatabaseHas("galleries", db.Values{"id": gallery.ID, "cover_photo_id": nil})
}

func TestOwnersCanViewAPhotoAndItsThumbnail(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photo := client.Create(factories.Photo.For("gallery", gallery), withFiles)
	putFile(t, client, photo.Path, "original bytes")
	putFile(t, client, *photo.ThumbnailPath, "thumbnail bytes")

	client.ActingAs(&user).Get(photoURL(photo) + "/file").AssertOK().AssertSee("original bytes")
	client.ActingAs(&user).Get(photoURL(photo) + "/thumbnail").AssertOK().AssertSee("thumbnail bytes")
}

func TestTheThumbnailFallsBackToTheOriginalUntilItIsReady(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photo := client.Create(factories.Photo.For("gallery", gallery))
	putFile(t, client, photo.Path, "original bytes")

	client.ActingAs(&user).Get(photoURL(photo) + "/thumbnail").AssertOK().AssertSee("original bytes")
}

func TestBrowsersMayKeepPhotosPrivately(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	intruder := client.Create(factories.User)
	gallery := client.Create(factories.Gallery.For("user", user))
	photo := client.Create(factories.Photo.For("gallery", gallery))
	putFile(t, client, photo.Path, "original bytes")

	for _, image := range []string{"/file", "/thumbnail"} {
		client.ActingAs(&user).Get(photoURL(photo)+image).
			AssertOK().
			AssertHeaderContains("Cache-Control", "private").
			AssertHeaderContains("Cache-Control", "max-age=31536000").
			AssertHeaderContains("Cache-Control", "immutable")

		client.ActingAs(&intruder).Get(photoURL(photo) + image).
			AssertNotFound().
			AssertHeaderMissing("Cache-Control")
	}
}

func TestPhotoFilesArePrivate(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	intruder := client.Create(factories.User)
	photo := client.Create(factories.Photo)
	putFile(t, client, photo.Path, "original bytes")

	for _, image := range []string{"/file", "/thumbnail"} {
		client.NewBrowser().Get(photoURL(photo) + image).AssertRedirect("/login")
		client.ActingAs(&intruder).Get(photoURL(photo) + image).AssertNotFound()
	}
}

func withFiles(photo *models.Photo) {
	photo.Path = "galleries/original.jpg"
	photo.ThumbnailPath = new("galleries/thumbnail.jpg")
}

func photoURL(photo models.Photo) string {
	return fmt.Sprintf("/galleries/%d/photos/%d", photo.GalleryID, photo.ID)
}

func onlyPhoto(t *testing.T, client *laraveltest.Client, gallery models.Gallery) models.Photo {
	t.Helper()

	client.AssertDatabaseCount("photos", 1)

	photo, err := model.Query[models.Photo]().WhereEq("gallery_id", gallery.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return photo
}
