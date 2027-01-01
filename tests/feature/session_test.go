package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestPrivateSession(t *testing.T) {
	c := tests.New(t)
	user := c.Create(factories.User)
	c.WithoutRedirects().Get("/dashboard").AssertRedirect("/login")
	c.Get("/register").AssertNotFound()
	c.Post("/register", nil).AssertNotFound()
	form := url.Values{"email": {strings.ToUpper(user.Email)}, "password": {"wrong"}}
	c.WithHeader("Accept", "application/json").Post("/login", form).AssertStatus(422).AssertInvalid("email").AssertGuest()
	form.Set("password", "password")
	c.Post("/login", form).AssertRedirect("/dashboard").AssertAuthenticatedAs(&user)
	c.Get("/dashboard").AssertOK().AssertInertia("Dashboard").AssertProp("name", user.Name)
	c.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
	c.WithoutRedirects().Get("/dashboard").AssertRedirect("/login")
	// Each tab clears its history, even after the first has consumed the logout flash.
	for range 2 {
		c.Get("/login").AssertOK().AssertSee(`"clearHistory":true`)
	}
}

func TestLoginThrottling(t *testing.T) {
	c := tests.New(t).WithoutRedirects()
	user := c.Create(factories.User)
	form := url.Values{"email": {user.Email}, "password": {"wrong"}}
	for range 5 {
		c.WithHeader("Accept", "application/json").Post("/login", form).AssertStatus(422)
	}
	form.Set("password", "password")
	c.WithHeader("Accept", "application/json").Post("/login", form).AssertStatus(429)
	c.From("/login").Post("/login", form).AssertRedirectBackWithErrors("email")
}
