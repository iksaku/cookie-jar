package feature_test

import (
	"strings"
	"testing"

	"app/database/factories"
	"app/internal/cookiejar"
	"app/tests"
	"go.laravel.com/factory"
	"go.laravel.com/webtest"
)

func TestFirstVisitAndInertiaNavigation(t *testing.T) {
	c := tests.New(t)
	login := c.Get("/login").AssertOK().AssertInertia("Login").AssertSee("data-server-rendered").
		AssertSee("Qué gusto verte").AssertSee("<form").AssertSee(`id="password"`).AssertSee("Iniciar sesión · Cookie Jar")
	if strings.Count(login.Body, "<title") != 1 {
		t.Fatal("expected one login title")
	}
	c.Get("/missing").AssertNotFound().AssertInertia("Error").AssertSee("data-server-rendered").AssertSee(`href="/dashboard"`).AssertSee("No pudimos abrir esta página.")
	user := c.Create(factories.User)
	c.ActingAs(&user).Get("/dashboard").Reload().AssertOK().AssertHeader("X-Inertia", "true").AssertDontSee("<html").AssertInertia("Dashboard").AssertProp("name", user.Name)
}

func TestPrivateRendersAreEscapedAndIsolated(t *testing.T) {
	c := tests.New(t)
	const payload = "</script><script>globalThis.injected=true</script>"
	a := c.Create(factories.User.State(func(_ *factory.Faker, u *cookiejar.User) { u.Name = payload }))
	b := c.Create(factories.User.State(func(_ *factory.Faker, u *cookiejar.User) { u.Name = "Beatriz" }))
	first, second := c.ActingAs(&a), c.NewBrowser().ActingAs(&b)
	done := make(chan *webtest.Response, 1)
	for range 3 {
		go func() { done <- first.Get("/dashboard") }()
		second.Get("/dashboard").AssertOK().AssertSee("data-server-rendered").AssertSee("Hola, Beatriz").AssertDontSee("globalThis.injected").AssertSee("Tu primera galleta va aquí.")
		(<-done).AssertOK().AssertSee("data-server-rendered").AssertSeeHTML("Hola, &lt;/script&gt;&lt;script&gt;globalThis.injected=true&lt;/script&gt;").AssertDontSeeHTML(payload).AssertDontSee("Beatriz")
	}
}

func TestClientRendering(t *testing.T) {
	c := tests.New(t, map[string]string{"INERTIA_SSR": "false"})
	c.Get("/login").AssertOK().AssertDontSee("data-server-rendered").AssertSee(`<div id="app"></div>`).AssertInertia("Login")
}

func TestRendererRecovery(t *testing.T) {
	c := tests.WithRenderer(t, `globalThis.renderPage=async p=>{if(p.component==='Login')throw Error('no');return {head:[],body:'<div id="app" data-server-rendered="true">recovered</div>'}}`)
	c.Get("/login").AssertOK().AssertDontSee("data-server-rendered").AssertInertia("Login")
	c.Get("/missing").AssertNotFound().AssertSee("recovered").AssertSee("<title")
}
