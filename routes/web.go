package routes

import (
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/galleries"
	"app/handlers/photofiles"
	"app/handlers/photos"
	"app/handlers/photothumbnails"
	"app/handlers/registrations"
	"app/handlers/sessions"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/register", registrations.Create).Name("register")
		route.Post("/register", registrations.Store)
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Delete("/logout", sessions.Destroy).Name("logout")

		route.Get("/galleries", galleries.Index).Name("home")
		route.Resource("galleries", routing.Resource{
			Store:   galleries.Store,
			Show:    galleries.Show,
			Update:  galleries.Update,
			Destroy: galleries.Destroy,
		})

		route.Prefix("/galleries/{gallery}").Name("galleries.").Group(galleryPhotos)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func galleryPhotos(route *routing.Router) {
	route.Limits(web.Limits{Uploads: 25 << 20}).Resource("photos", routing.Resource{
		Store: photos.Store,
	})
	route.Resource("photos", routing.Resource{
		Update:  photos.Update,
		Destroy: photos.Destroy,
	})

	// Thumbnail URLs carry the photo's updated_at and originals never change, so browsers may keep both...
	route.Middleware(middleware.CacheHeaders{
		Private:   true,
		MaxAge:    365 * 24 * time.Hour,
		Immutable: true,
	}).Group(func(route *routing.Router) {
		route.Get("/photos/{photo}/file", photofiles.Show).Name("photos.file")
		route.Get("/photos/{photo}/thumbnail", photothumbnails.Show).Name("photos.thumbnail")
	})
}
