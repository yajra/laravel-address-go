// Package address provides Philippine Standard Geographic Code lookups for Laravel for Go.
package address

import (
	"context"
	"fmt"
	"regexp"
	"slices"

	laravel "go.laravel.com"
	"go.yajrabox.com/address/migrations"
)

// Config holds application-level address settings. New applies overrides
// after reading the environment on each registration.
type Config struct {
	Tables     migrations.Tables
	Migrations bool
	// PublicationPath selects a local PSA workbook instead of the embedded snapshot.
	PublicationPath string
	// PublicationSheet is a one-based worksheet number, including hidden sheets.
	PublicationSheet int
}

// Package registers the lookup service, migrations and PSGC seeder.
type Package struct {
	configure []func(*Config)
}

var _ laravel.Package = (*Package)(nil)

// New returns an address package for laravel.Options.Packages.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Service belongs to one application. All database calls use the caller's context.
type Service struct {
	cfg Config
}

// From returns the service registered on the application carried by ctx.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// Register rebuilds configuration for each application and migration discovery pass.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Tables:           migrations.DefaultTables(),
		Migrations:       env.Bool("ADDRESS_MIGRATIONS", true),
		PublicationPath:  env.String("ADDRESS_PUBLICATION_PATH", ""),
		PublicationSheet: env.Int("ADDRESS_PUBLICATION_SHEET", 4),
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if cfg.PublicationSheet < 1 || (cfg.PublicationPath == "" && cfg.PublicationSheet != 4) {
		return fmt.Errorf("address: ADDRESS_PUBLICATION_SHEET must be positive and the embedded publication uses sheet 4")
	}
	t := cfg.Tables
	seen := make(map[string]bool)
	for _, table := range []string{t.Regions, t.Provinces, t.Cities, t.Barangays} {
		if !identifier.MatchString(table) || seen[table] {
			return fmt.Errorf("address: invalid or duplicate table %q", table)
		}
		seen[table] = true
	}

	s := &Service{cfg: cfg}
	app.Services(s)
	if cfg.Migrations {
		app.Migrations(migrations.For(cfg.Tables)...)
	}
	app.Seeders(laravel.Seeder{Name: Seeder, Run: s.Seed})
	return nil
}
