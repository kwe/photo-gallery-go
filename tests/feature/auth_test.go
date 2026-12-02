package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestGuestsCanViewTheRegisterAndLoginPages(t *testing.T) {
	client := tests.New(t)

	client.Get("/register").AssertOK().AssertInertia("Auth/Register").AssertProp("auth.user", nil)
	client.Get("/login").AssertOK().AssertInertia("Auth/Login")
}

func TestPeopleCanRegister(t *testing.T) {
	client := tests.New(t)

	client.Post("/register", url.Values{
		"name":                  {"Ada Lovelace"},
		"email":                 {"Ada@Example.com"},
		"password":              {"correct-horse-battery"},
		"password_confirmation": {"correct-horse-battery"},
	}).AssertRedirect("/galleries").AssertAuthenticated()

	client.AssertDatabaseHas("users", db.Values{"name": "Ada Lovelace", "email": "ada@example.com"})
}

func TestRegistrationRequiresAConfirmedPasswordAndAUniqueEmail(t *testing.T) {
	client := tests.New(t)
	existing := client.Create(factories.User)

	client.Post("/register", url.Values{
		"name":                  {"Ada Lovelace"},
		"email":                 {existing.Email},
		"password":              {"correct-horse-battery"},
		"password_confirmation": {"something-else"},
	}).AssertInvalid("email", "password").AssertGuest()
}

func TestUsersCanLogIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).
		AssertRedirect("/galleries").
		AssertAuthenticatedAs(&user)
}

func TestUsersCanAskToBeRemembered(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}, "remember": {"true"}}).
		AssertRedirect("/galleries").
		AssertCookiePresent("remember_web")
}

func TestUsersCannotLogInWithTheWrongPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"not-the-password"}}).
		AssertInvalid("email").
		AssertGuest()
}

func TestRepeatedFailedLoginsAreThrottled(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	for range 5 {
		client.Post("/login", url.Values{"email": {user.Email}, "password": {"not-the-password"}}).
			AssertInvalidMessage("email", "do not match")
	}

	login := url.Values{"email": {user.Email}, "password": {"password"}}
	client.Post("/login", login).AssertInvalidMessage("email", "Too many login attempts").AssertGuest()

	client.Travel(time.Minute)
	client.Post("/login", login).AssertAuthenticatedAs(&user)
}

func TestLoggedInUsersAreSentAwayFromTheLoginPage(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/login").AssertRedirect("/galleries")
}

func TestUsersCanLogOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Delete("/logout").AssertRedirect("/").AssertGuest()
}
