// Package bootstrap owns the demo's driver, routes and public lookup policy.
package bootstrap

import (
	"context"
	"embed"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.yajrabox.com/address"
)

//go:embed views
var files embed.FS

// New boots a local app with an isolated SQLite database.
func New(url string) (*laravel.App, error) {
	views, err := fs.Sub(files, "views")
	if err != nil {
		return nil, err
	}
	options := laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "local", "APP_URL": url, "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory",
			"CACHE_STORE": "memory", "LOG_CHANNEL": "stderr",
		}),
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{address.New(func(cfg *address.Config) {
			// This loopback demo deliberately allows unauthenticated lookups.
			cfg.Middleware = nil
		})},
		Views:  views,
		Routes: laravel.Routes{Web: routes},
	}
	migrations, err := laravel.Migrations(options)
	if err != nil {
		return nil, err
	}
	app, err := laravel.New(options)
	if err != nil {
		return nil, err
	}
	ctx := app.Context(context.Background())
	migrator := db.Migrator{DB: db.From(ctx), Migrations: migrations}
	if _, err = migrator.Migrate(ctx); err == nil {
		err = app.Seed(ctx, address.Seeder)
	}
	if err != nil {
		app.Close()
		return nil, err
	}
	return app, nil
}
