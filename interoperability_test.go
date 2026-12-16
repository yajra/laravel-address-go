package address_test

import (
	"context"
	"os"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.yajrabox.com/address"
)

// Use the PHP package's own SQLite schema and seeded rows. The application
// provides the user table and session guard. No Go address migrations should run.
func TestExistingPHPDatabase(t *testing.T) {
	schema, err := os.ReadFile("testdata/laravel.sql")
	if err != nil {
		t.Fatal(err)
	}
	user := User{ID: 1, Password: "test-hash"}
	c := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{address.New()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Seeders: []laravel.Seeder{{Name: "users", Run: func(ctx context.Context) error {
			return db.Table("users").Insert(ctx, db.Values{"id": user.ID, "password": user.Password, "remember_token": ""})
		}}},
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			router.Get("/login", func(*web.Request) *web.Response { return web.Text("Sign in") }).Name("login")
			router.Post("/login", func(r *web.Request) *web.Response {
				if err := auth.Login(r, &user, false); err != nil {
					return web.Fail(err)
				}
				return web.Text("Signed in")
			})
			router.Post("/logout", func(r *web.Request) *web.Response {
				if err := auth.Logout(r); err != nil {
					return web.Fail(err)
				}
				return web.Text("Signed out")
			})
		}},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite::memory:", "ADDRESS_MIGRATIONS": "false", "ADDRESS_REGISTER_SEEDER": "false",
	}))
	ctx := c.Context()
	if _, err := db.Unprepared(ctx, string(schema)); err != nil {
		t.Fatal(err)
	}
	c.Command("migrate").AssertSuccessful()
	if _, err := db.Unprepared(ctx, "CREATE TABLE users (id INTEGER PRIMARY KEY, password TEXT, remember_token TEXT)"); err != nil {
		t.Fatal(err)
	}
	c.Command("db:seed").AssertSuccessful()
	c.AssertDatabaseCount("users", 1)
	const path = "/api/address/barangays/0102801"
	browser := c.NewBrowser().WithoutRedirects()
	browser.Get(path).AssertRedirect("/login")
	browser.GetJSON(path).AssertUnauthorized()
	browser.Post("/login", nil).AssertOK()
	browser.GetJSON(path).AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.code", "0102801001")
	browser.Post("/logout", nil).AssertOK()
	browser.GetJSON(path).AssertUnauthorized()

	fields := address.HasAddress{
		Street: new("42 Main"), RegionID: new("01"), ProvinceID: new("01028"),
		CityID: new("0102801"), BarangayID: new("0102801001"),
	}
	location, err := fields.Resolve(ctx)
	if err != nil || location.String() != "42 Main Adams, Adams, Ilocos Norte" || location.Region.Name != "Region I (Ilocos Region)" {
		t.Fatalf("location %+v, %v", location, err)
	}
	c.AssertDatabaseCount("barangays", 1).AssertNothingReported()
}
