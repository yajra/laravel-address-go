// Package address provides Philippine Standard Geographic Code lookups for Laravel for Go.
package address

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/web"
	"go.yajrabox.com/address/migrations"
)

// Config holds application-level address settings. New applies overrides
// after reading the environment on each registration.
type Config struct {
	// Prefix is the full route prefix. Web includes the host's web middleware.
	Prefix string
	Web    bool
	// Middleware runs after the group middleware. Defaults to auth.Authenticate{}.
	Middleware []web.Middleware
	// CacheTTL controls lookup caching in Laravel's default store. Zero disables it.
	CacheTTL   time.Duration
	Tables     migrations.Tables
	Migrations bool
	// RegisterSeeder includes address:psgc in Laravel's db:seed command.
	// Disable it when the application shares prepopulated reference tables.
	RegisterSeeder bool
	// PublicationPath selects a local PSA workbook instead of the embedded snapshot.
	PublicationPath string
	// PublicationSheet is a one-based worksheet number, including hidden sheets.
	PublicationSheet int
	// PublicationSheetName selects an exact worksheet name and takes precedence over the number.
	PublicationSheetName string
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
	cfg              Config
	namedConnections []string
}

// From returns the service registered on the application carried by ctx.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

var routePrefix = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)*$`)
var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// Register rebuilds configuration for each application and migration discovery pass.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Prefix:     env.String("ADDRESS_PREFIX", "/api/address"),
		Web:        true,
		Middleware: []web.Middleware{auth.Authenticate{}},
		// Laravel for Go requires a positive duration even for reference data.
		CacheTTL:        env.Value("ADDRESS_CACHE_TTL", 100*365*24*time.Hour, time.ParseDuration),
		Tables:          migrations.DefaultTables(),
		Migrations:      env.Bool("ADDRESS_MIGRATIONS", true),
		RegisterSeeder:  env.Bool("ADDRESS_REGISTER_SEEDER", true),
		PublicationPath: env.String("ADDRESS_PUBLICATION_PATH", ""),
	}
	sheet := env.String("ADDRESS_PUBLICATION_SHEET", "4")
	if index, err := strconv.Atoi(sheet); err == nil {
		cfg.PublicationSheet = index
	} else {
		cfg.PublicationSheetName = sheet
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if cfg.Prefix != "" {
		cfg.Prefix = "/" + strings.Trim(cfg.Prefix, "/")
		cfg.Prefix = strings.TrimSuffix(cfg.Prefix, "/")
	}
	if !routePrefix.MatchString(cfg.Prefix) {
		return fmt.Errorf("address: invalid ADDRESS_PREFIX %q", cfg.Prefix)
	}
	if cfg.CacheTTL < 0 {
		return fmt.Errorf("address: ADDRESS_CACHE_TTL must not be negative")
	}
	for _, mw := range cfg.Middleware {
		if mw == nil {
			return fmt.Errorf("address: route middleware cannot be nil")
		}
	}
	cfg.Middleware = slices.Clone(cfg.Middleware)
	selector := cfg.worksheet()
	if strings.TrimSpace(selector) == "" || (cfg.PublicationSheetName == "" && cfg.PublicationSheet < 1) {
		return fmt.Errorf("address: ADDRESS_PUBLICATION_SHEET requires a positive index or a worksheet name")
	}
	if cfg.PublicationPath == "" && selector != "4" && selector != "PSGC" {
		return fmt.Errorf("address: ADDRESS_PUBLICATION_SHEET must select sheet 4 (PSGC) for the embedded publication")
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
	// Laravel shares the default pool with its DB_CONNECTION alias.
	database := app.Config().Database
	for name := range database.Connections {
		if name != database.Default {
			s.namedConnections = append(s.namedConnections, name)
		}
	}
	app.Services(s)
	if cfg.Web {
		app.Web(s.routes)
	} else {
		app.Bare(s.routes)
	}
	if cfg.Migrations {
		app.Migrations(migrations.For(cfg.Tables)...)
	}
	if cfg.RegisterSeeder {
		app.Seeders(laravel.Seeder{Name: Seeder, Run: s.Seed})
	}
	return s.registerForm(app)
}

func (cfg Config) worksheet() string {
	if cfg.PublicationSheetName != "" {
		return cfg.PublicationSheetName
	}
	return strconv.Itoa(cfg.PublicationSheet)
}
