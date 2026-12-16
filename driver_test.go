package address_test

import (
	"context"
	"errors"
	"os"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
	"go.yajrabox.com/address"
	"go.yajrabox.com/address/migrations"
)

// Run against a disposable server with ADDRESS_TEST_DATABASE_URL. RefreshDatabase
// creates a separate test database and runs the package migrations there.
func TestDatabaseDriver(t *testing.T) {
	url := os.Getenv("ADDRESS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ADDRESS_TEST_DATABASE_URL for PostgreSQL, MySQL or MariaDB")
	}
	c := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{postgres.Driver, mysql.Driver},
		Packages:   []laravel.Package{address.New(func(cfg *address.Config) { cfg.Middleware = nil })},
		Migrations: []db.Migration{{Name: "2026_01_01_000000_contacts", Run: migrateContacts}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": url, "CACHE_STORE": "memory"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	s := address.From(ctx)
	rollback := errors.New("discard import")
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := s.Seed(tx); err != nil {
			return err
		}
		if n, err := db.Table("barangays").Count(tx); err != nil || n != 42010 {
			t.Fatalf("inside transaction: %d, %v", n, err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	c.AssertDatabaseEmpty("regions").AssertDatabaseEmpty("barangays")
	c.Seed(address.Seeder)
	c.AssertDatabaseCount("regions", 18).AssertDatabaseCount("provinces", 118).
		AssertDatabaseCount("cities", 1655).AssertDatabaseCount("barangays", 42010)
	c.GetJSON("/api/address/cities/13/13806").AssertOK().AssertJSONCount("", 14)
	c.GetJSON("/api/address/cities/01/13806").AssertOK().AssertJSONCount("", 0)
	c.GetJSON("/api/address/barangays/0102801").AssertOK().AssertJSONCount("", 1)
	if err := db.Table("contacts").Insert(ctx, db.Values{
		"street": "42 Main", "region_id": "01", "province_id": "01028", "city_id": "0102801", "barangay_id": "0102801001",
	}); err != nil {
		t.Fatal(err)
	}
	fields, err := db.Table("contacts").First[address.HasAddress](ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fields.Address(ctx); err != nil || got != "42 Main Adams, Adams, Ilocos Norte" {
		t.Fatalf("address %q, %v", got, err)
	}
	c.AssertDatabaseCount("contacts", 1)
}

// MySQL and MariaDB commit open transactions on ALTER TABLE. Exercise removal
// and re-adding the fields before RefreshDatabase starts the test transaction.
func migrateContacts(ctx context.Context) error {
	if err := schema.Create(ctx, "contacts", func(b *schema.Blueprint) {
		b.ID()
		migrations.Address(b)
	}); err != nil {
		return err
	}
	if err := migrations.DropAddress(ctx, "contacts"); err != nil {
		return err
	}
	return schema.Alter(ctx, "contacts", migrations.Address)
}
