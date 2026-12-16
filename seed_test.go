package address_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
	"go.yajrabox.com/address"
	"go.yajrabox.com/address/migrations"
)

func newApp(t *testing.T, changes ...func(*address.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Packages:   []laravel.Package{address.New(changes...)},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
}

func TestPSGC(t *testing.T) {
	client := newApp(t, func(cfg *address.Config) {
		// Optionally replay the original workbook through the XLSX importer.
		cfg.PublicationPath = os.Getenv("ADDRESS_TEST_WORKBOOK")
	})
	client.Seed(address.Seeder)
	ctx := client.Context()
	checkRows[address.Region](t, ctx, "regions", 18, "afb41ccba4d7d9d76e6dddd1b75a106eefbdba191414d25be58d30af913d0718")
	checkRows[address.Province](t, ctx, "provinces", 118, "270dbf44dbba0405254f32b664981fd373de7782cda95a9dd5793e45ece1a35c")
	checkRows[address.City](t, ctx, "cities", 1655, "a6dad0b7a8fac91fc2b93c86baf25cf7e7f048e655da16153fd6a06e0f6ccb62")
	rows := checkRows[address.Barangay](t, ctx, "barangays", 42010, "f2c232a5fa8274a741b7c60176a815328c67fd91b56723c28b53219a07e4381e")

	totals := make(map[string]int)
	for _, row := range rows {
		totals[row.RegionID]++
	}
	for region, want := range map[string]int{
		"01": 3267, "02": 2311, "03": 3105, "04": 3992, "05": 3471, "06": 3389,
		"07": 2312, "08": 4365, "09": 2314, "10": 2022, "11": 1162, "12": 1097,
		"13": 1715, "14": 1178, "16": 1312, "17": 1460, "18": 1353, "19": 2185,
	} {
		if totals[region] != want {
			t.Errorf("region %s has %d barangays, want %d", region, totals[region], want)
		}
	}
	client.AssertDatabaseMissing("cities", db.Values{"code": "1380600000"}).
		AssertDatabaseHas("provinces", db.Values{"code": "1380600000", "name": "City of Manila"}).
		AssertDatabaseHas("cities", db.Values{"name": "Caloocan", "city_id": "1380100"}).
		AssertDatabaseHas("barangays", db.Values{"code": "0102801001", "correspondence_code": "012801001"})
}

// The hashes are from the PHP seeder at c44c86a, using SQLite and
// json_encode(..., JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES) in ID order.
func checkRows[T any](t *testing.T, ctx context.Context, table string, count int, digest string) []T {
	t.Helper()
	rows, err := db.Table(table).OrderBy("id").Get[T](ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != count {
		t.Fatalf("%s: got %d rows, want %d", table, len(rows), count)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rows); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(bytes.TrimSpace(buf.Bytes()))); got != digest {
		t.Errorf("%s differs from the PHP publication: got %s, want %s, first row %+v", table, got, digest, rows[0])
	}
	return rows
}

func TestFailedSeedRollsBackEarlierTablesAndBatches(t *testing.T) {
	c := newApp(t)
	ctx := c.Context()
	err := db.Table("barangays").Insert(ctx, db.Values{
		"code": "1999908010", "name": "Existing", "region_id": "19",
		"province_id": "19999", "city_id": "1999908", "correspondence_code": "124712048",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := address.From(ctx).Seed(ctx); err == nil || !strings.Contains(err.Error(), "barangays") {
		t.Fatalf("expected duplicate in last batch, got %v", err)
	}
	c.AssertDatabaseEmpty("regions").AssertDatabaseEmpty("provinces").AssertDatabaseEmpty("cities").
		AssertDatabaseCount("barangays", 1).AssertDatabaseHas("barangays", db.Values{"name": "Existing"})
}

func TestSeedRespectsContextAndPublication(t *testing.T) {
	c := newApp(t, func(cfg *address.Config) { cfg.PublicationPath = "missing.xlsx" })
	ctx := c.Context()
	if err := address.From(ctx).Seed(ctx); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	c = newApp(t)
	ctx, cancel := context.WithCancel(c.Context())
	cancel()
	if err := address.From(ctx).Seed(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
	c.AssertDatabaseEmpty("regions")
}

// The OpenSpout fixture has a notes sheet and a PSGC sheet without dimensions.
// Its data rows have one fewer and one more cell than the header, respectively.
func TestConfiguredWorksheet(t *testing.T) {
	for _, sheet := range []string{"PSGC", "2"} {
		t.Run(sheet, func(t *testing.T) {
			c := laraveltest.New(t, laravel.Options{
				Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{address.New()},
			}, laraveltest.Env(map[string]string{
				"DATABASE_URL": "sqlite::memory:", "ADDRESS_PUBLICATION_PATH": "testdata/worksheets.xlsx",
				"ADDRESS_PUBLICATION_SHEET": sheet,
			}), laraveltest.RefreshDatabase)
			c.Seed(address.Seeder)
			c.AssertDatabaseCount("regions", 2).
				AssertDatabaseHas("regions", db.Values{
					"code": "0100000000", "name": "Region I", "region_id": "01", "correspondence_code": "010000000",
				}).
				AssertDatabaseHas("regions", db.Values{
					"code": "0200000000", "name": "Region II", "region_id": "02", "correspondence_code": "020000000",
				})
			c.AssertDatabaseEmpty("provinces").AssertDatabaseEmpty("cities").AssertDatabaseEmpty("barangays")
		})
	}
	c := newApp(t, func(cfg *address.Config) {
		cfg.PublicationPath = "testdata/worksheets.xlsx"
		cfg.PublicationSheetName = "psgc"
	})
	if err := address.From(c.Context()).Seed(c.Context()); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("sheet names must match exactly, got %v", err)
	}
	c.AssertDatabaseEmpty("regions")
}

func TestExplicitImportWithoutRegisteredSeeder(t *testing.T) {
	c := newApp(t, func(cfg *address.Config) {
		cfg.RegisterSeeder = false
		cfg.PublicationPath = "testdata/worksheets.xlsx"
		cfg.PublicationSheetName = "PSGC"
	})
	c.Seed()
	c.AssertDatabaseEmpty("regions")
	if err := address.From(c.Context()).Seed(c.Context()); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("regions", 2)
}

func TestAddressColumns(t *testing.T) {
	c := newApp(t)
	ctx := c.Context()
	if err := schema.Create(ctx, "contacts", func(t *schema.Blueprint) {
		t.ID()
		migrations.Address(t)
	}); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"region_id", "province_id", "city_id", "barangay_id"} {
		if ok, err := schema.HasIndex(ctx, "contacts", column); err != nil || !ok {
			t.Fatalf("missing index on %s: %v", column, err)
		}
	}
	if err := db.Table("contacts").Insert(ctx, db.Values{"id": 1}); err != nil {
		t.Fatal(err)
	}
	if err := migrations.DropAddress(ctx, "contacts"); err != nil {
		t.Fatal(err)
	}
	if cols, err := schema.Columns(ctx, "contacts"); err != nil || len(cols) != 1 || cols[0].Name != "id" {
		t.Fatalf("remaining columns: %v, %v", cols, err)
	}
	c.AssertDatabaseCount("contacts", 1)
}

func TestInvalidConfigStopsStartup(t *testing.T) {
	for name, change := range map[string]func(*address.Config){
		"negative TTL":           func(cfg *address.Config) { cfg.CacheTTL = -1 },
		"wildcard prefix":        func(cfg *address.Config) { cfg.Prefix = "/example/{path}" },
		"invalid table":          func(cfg *address.Config) { cfg.Tables.Cities = "invalid table" },
		"same table":             func(cfg *address.Config) { cfg.Tables.Cities = "provinces" },
		"sheet zero":             func(cfg *address.Config) { cfg.PublicationSheet = 0 },
		"blank sheet":            func(cfg *address.Config) { cfg.PublicationSheetName = " " },
		"wrong embedded name":    func(cfg *address.Config) { cfg.PublicationSheetName = "Notes" },
		"missing embedded sheet": func(cfg *address.Config) { cfg.PublicationSheet = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			app, err := laravel.New(laravel.Options{
				Config: laraveltest.Config(), Env: config.NewEnv(nil),
				Packages: []laravel.Package{address.New(change)},
			})
			if app != nil {
				app.Close()
			}
			if err == nil || !strings.Contains(err.Error(), "address:") {
				t.Fatalf("expected package configuration error, got %v", err)
			}
		})
	}
}
