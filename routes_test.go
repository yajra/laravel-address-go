package address_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/urls"
	"go.laravel.com/web"
	"go.yajrabox.com/address"
	"go.yajrabox.com/address/migrations"
)

type User struct {
	ID            int64
	Password      string
	RememberToken string
}

func (u User) AuthIdentifier() string    { return fmt.Sprint(u.ID) }
func (u User) AuthPassword() string      { return u.Password }
func (u User) AuthRememberToken() string { return u.RememberToken }

func TestLookupRoutes(t *testing.T) {
	c := newApp(t)
	guest := c.GetJSON("/api/address/regions")
	guest.AssertUnauthorized().AssertExactJSON(map[string]string{"message": "Unauthenticated."})
	c.Seed(address.Seeder)
	client := c.ActingAs(&User{ID: 1})
	// SHA-256 of the unescaped JSON arrays returned by authenticated PHP
	// requests on SQLite. These cover exact ordering, field names and JSON types.
	const ilocosNorte = "5bdf48cdcfe7c13eefdaf30fdb579ff9521732cad1b5fbbd720f8bdb0555a839"
	for _, tc := range []struct{ path, name, digest string }{
		{"regions", "regions.all", "f3e8636cebb4390ead4a553cb03db5bdf83ef4e3c70a8bebd13c1eb471f130af"},
		{"provinces", "provinces.all", "270dbf44dbba0405254f32b664981fd373de7782cda95a9dd5793e45ece1a35c"},
		{"provinces/01", "provinces.region", "f37b13ddb8ec59eb6ddf909e4920303e3b566c6aa4a34b0b5e4c64d4f974fd7c"},
		{"provinces/13", "provinces.region", "5444eeb70d642b4120a50d98322bd00b1f7d8341e2b9dc44533dd80792c5391f"},
		{"cities/01028", "cities.province", ilocosNorte},
		{"cities/01/01028", "cities.region.province", ilocosNorte},
		{"cities/13806", "cities.province", "caff4bafdbc81c2d0f35a6b6fdd9c64536acb01dbb86810ceb42af7a4f74d3e7"},
		{"barangays/0102801", "barangay.city", "bfd5c7d97e11c796befcedc900dbf10be74a8e4751661303a2005ab9ff3a0ac0"},
		{"barangays/1380601", "barangay.city", "3398cf5ae7990192714afecb7f23514ba8bb0009c30facac1e346613732193a1"},
	} {
		path := "/api/address/" + tc.path
		c.GetJSON(path).AssertUnauthorized()
		res := client.GetJSON(path)
		res.AssertOK().AssertHeader("Content-Type", "application/json")
		if name := res.Request.Route().Name; name != "address."+tc.name {
			t.Errorf("%s: route name %s", path, name)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256([]byte(res.Body))); got != tc.digest {
			t.Errorf("%s differs from PHP: got %s, want %s; response starts %.180s", path, got, tc.digest, res.Body)
		}
	}
	for _, path := range []string{"provinces/99", "cities/02/01028", "barangays/0000000", "cities/no-such-id"} {
		res := client.GetJSON("/api/address/" + path)
		res.AssertOK()
		if res.Body != "[]" {
			t.Errorf("%s: want [], got %s", path, res.Body)
		}
	}
	ctx := client.Context()
	s := address.From(ctx)
	cities, err := s.CitiesByRegion(ctx, "01")
	if err != nil || len(cities) != 125 || cities[0].Name != "Adams" {
		t.Fatalf("region cities: %d, %v", len(cities), err)
	}
	barangays, err := s.BarangaysByRegionProvinceAndCity(ctx, "01", "01028", "0102801")
	want := address.Barangay{ID: 2894, Code: "0102801001", Name: "Adams", RegionID: "01", ProvinceID: "01028", CityID: "0102801", CorrespondenceCode: "012801001"}
	if err != nil || len(barangays) != 1 || barangays[0] != want {
		t.Fatalf("barangays: %+v, %v", barangays, err)
	}
	for _, ids := range [][3]string{{"02", "01028", "0102801"}, {"01", "01029", "0102801"}, {"01", "01028", "0203101"}} {
		rows, err := s.BarangaysByRegionProvinceAndCity(ctx, ids[0], ids[1], ids[2])
		if err != nil || len(rows) != 0 {
			t.Fatalf("mismatched %v: %d rows, %v", ids, len(rows), err)
		}
	}
}

type marker struct{}

func (marker) Handle(r *web.Request, next web.Next) *web.Response {
	return next(r).WithHeader("X-Address-Session", fmt.Sprint(r.HasSession()))
}

func TestCustomTablesPrefixAndMiddleware(t *testing.T) {
	c := newApp(t, func(cfg *address.Config) {
		cfg.Prefix = "geo/lookup/"
		cfg.Middleware = []web.Middleware{marker{}}
		cfg.Tables = migrations.Tables{Regions: "ph_regions", Provinces: "ph_provinces", Cities: "ph_cities", Barangays: "ph_barangays"}
	})
	c.Seed(address.Seeder)
	c.GetJSON("/geo/lookup/cities/01/01028").AssertOK().AssertHeader("X-Address-Session", "true").AssertJSONCount("", 23)
	c.GetJSON("/api/address/regions").AssertNotFound()
	c.AssertDatabaseCount("ph_barangays", 42010)
	c.GetJSON("/geo/lookup/regions").AssertOK().AssertJSONCount("", 18)
	u, err := urls.Route(c.Context(), "address.barangay.city", "cityId", "0102801")
	if err != nil || !strings.HasSuffix(u, "/geo/lookup/barangays/0102801") {
		t.Fatalf("named route: %q, %v", u, err)
	}
}

func TestBareRoutesAndEnvironmentPrefix(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{address.New(func(cfg *address.Config) {
			cfg.Web = false
			cfg.Middleware = []web.Middleware{marker{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "ADDRESS_PREFIX": "/lookups"}), laraveltest.RefreshDatabase)
	c.GetJSON("/lookups/regions").AssertOK().AssertHeader("X-Address-Session", "false").AssertJSONCount("", 0)
}

func TestLookupReportsMissingTableAndRecoversAfterMigration(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{address.New(func(cfg *address.Config) {
			cfg.Middleware = nil
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))
	c.GetJSON("/api/address/regions").AssertInternalServerError()
	c.Command("migrate").AssertSuccessful()
	c.GetJSON("/api/address/regions").AssertOK().AssertJSONCount("", 0)
}

// Migrate without RefreshDatabase so that the cache tests issue real committed reads.
func cachedApp(t *testing.T, ttl time.Duration, defaultName string) *laraveltest.Client {
	t.Helper()
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"
	cfg.Database.Default = defaultName
	cfg.Database.Connections = map[string]config.Connection{"tenant": {URL: "sqlite::memory:"}}
	if defaultName != "" {
		cfg.Database.Connections[defaultName] = config.Connection{URL: "sqlite::memory:"}
	}
	c := laraveltest.New(t, laravel.Options{
		Config: cfg, Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{address.New(func(cfg *address.Config) { cfg.CacheTTL = ttl })},
	})
	for _, ctx := range []context.Context{c.Context(), db.Connection(c.Context(), "tenant")} {
		if _, err := (db.Migrator{DB: db.From(ctx), Migrations: migrations.For(migrations.DefaultTables())}).Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestCacheIsolationAndTransactions(t *testing.T) {
	t.Run("unnamed default", func(t *testing.T) { checkCacheIsolation(t, "") })
	t.Run("named default", func(t *testing.T) { checkCacheIsolation(t, "primary") })
}

func checkCacheIsolation(t *testing.T, defaultName string) {
	t.Helper()
	c := cachedApp(t, time.Hour, defaultName)
	ctx := c.Context()
	tenant := db.Connection(ctx, "tenant")
	s := address.From(ctx)
	if rows, err := s.Regions(ctx); err != nil || len(rows) != 0 {
		t.Fatalf("pre-seed %v: %v", rows, err)
	}
	for database, name := range map[context.Context]string{ctx: "Original", tenant: "Tenant"} {
		if err := db.Table("regions").Insert(database, db.Values{"name": name, "region_id": "01", "code": "0100000000", "correspondence_code": "010000000"}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(ctx context.Context, want string) {
		t.Helper()
		rows, err := s.Regions(ctx)
		if err != nil || len(rows) != 1 || rows[0].Name != want {
			t.Fatalf("want %s, got %v, %v", want, rows, err)
		}
		rows[0].Name = "Modified by caller"
	}
	check(ctx, "Original")
	if _, err := db.Table("regions").WhereEq("region_id", "01").Update(ctx, db.Values{"name": "New"}); err != nil {
		t.Fatal(err)
	}
	check(ctx, "Original")
	if defaultName != "" {
		c.OnConnection(defaultName).AssertDatabaseCount("regions", 1)
		check(db.Connection(ctx, defaultName), "Original")
	}
	check(tenant, "Tenant")
	rollback := errors.New("rollback")
	err := db.Transaction(ctx, func(tx context.Context) error {
		check(tx, "New")
		if _, err := db.Table("regions").WhereEq("region_id", "01").Update(tx, db.Values{"name": "Temporary"}); err != nil {
			return err
		}
		check(tx, "Temporary")
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	check(ctx, "Original")
	c.Travel(2 * time.Hour)
	check(c.Context(), "New")
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Regions(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled cache hit: %v", err)
	}
}

func TestDefaultTTLInDatabaseCache(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{address.New()},
		Migrations: []db.Migration{{Name: "0001_create_cache", Run: cache.CreateTables}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CACHE_STORE": "database"}))
	c.Command("migrate").AssertSuccessful()
	ctx := c.Context()
	if err := db.Table("regions").Insert(ctx, db.Values{
		"region_id": "01", "code": "0100000000", "name": "Ilocos Region", "correspondence_code": "010000000",
	}); err != nil {
		t.Fatal(err)
	}
	s := address.From(ctx)
	if _, err := s.Regions(ctx); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("cache", 1)
	if _, err := db.Table("regions").WhereEq("region_id", "01").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if rows, err := s.Regions(ctx); err != nil || len(rows) != 1 || rows[0].Name != "Ilocos Region" {
		t.Fatalf("database cache hit: %v, %v", rows, err)
	}
}

func TestConcurrentLookups(t *testing.T) {
	c := cachedApp(t, time.Hour, "")
	ctx := c.Context()
	s := address.From(ctx)
	err := db.Table("provinces").Insert(ctx, db.Values{
		"region_id": "01", "province_id": "01028", "name": "Ilocos Norte", "code": "0102800000", "correspondence_code": "012800000",
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for range 5 {
				rows, err := s.ProvincesByRegion(ctx, "01")
				if err != nil || len(rows) != 1 || rows[0].Name != "Ilocos Norte" {
					t.Fatalf("unexpected result: %v, %v", rows, err)
				}
				rows[0].Name = "Changed"
			}
		})
	}
}
