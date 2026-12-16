// Package migrations creates Philippine lookup tables and adds nullable
// address fields to application tables.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Tables maps each PSGC level to its table.
type Tables struct {
	Regions, Provinces, Cities, Barangays string
}

// DefaultTables returns the names used by the PHP package.
func DefaultTables() Tables {
	return Tables{"regions", "provinces", "cities", "barangays"}
}

// For creates the final ten-digit schema, including correspondence codes.
// Applications sharing migrated PHP tables can disable package migrations.
func For(t Tables) []db.Migration {
	return []db.Migration{
		{Name: "2018_01_01_100000_address_regions", Run: create(t.Regions, false, false)},
		{Name: "2018_01_01_100001_address_provinces", Run: create(t.Provinces, true, false)},
		{Name: "2018_01_01_100002_address_cities", Run: create(t.Cities, true, true)},
		{Name: "2018_01_01_100003_address_barangays", Run: create(t.Barangays, true, true)},
	}
}

func create(name string, province, city bool) func(context.Context) error {
	return func(ctx context.Context) error {
		return schema.Create(ctx, name, func(t *schema.Blueprint) {
			t.ID()
			t.String("code").Length(10).Unique()
			t.String("name")
			t.String("region_id").Length(2).Index()
			if province {
				t.String("province_id").Length(5).Index()
				t.Index("region_id", "province_id")
			}
			if city {
				t.String("city_id").Length(7).Index()
				t.Index("region_id", "province_id", "city_id")
			}
			t.String("correspondence_code").Length(9)
		})
	}
}

// Address adds the five address fields to a schema.Create or schema.Alter blueprint.
func Address(t *schema.Blueprint) {
	t.String("street").Nullable()
	t.String("barangay_id").Length(10).Nullable().Index()
	t.String("city_id").Length(7).Nullable().Index()
	t.String("province_id").Length(5).Nullable().Index()
	t.String("region_id").Length(2).Nullable().Index()
}

// DropAddress removes the indexes before their columns, as required by SQLite.
func DropAddress(ctx context.Context, table string) error {
	return schema.Alter(ctx, table, func(t *schema.Blueprint) {
		for _, column := range []string{"region_id", "province_id", "city_id", "barangay_id"} {
			t.DropIndex(table + "_" + column + "_index")
		}
		t.DropColumn("region_id", "province_id", "city_id", "barangay_id", "street")
	})
}
