package address

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// HasAddress embeds the five nullable address columns in an application model.
// BarangayID holds the full PSGC, not the barangays table's numeric ID.
type HasAddress struct {
	Street     *string `json:"street"`
	BarangayID *string `json:"barangay_id"`
	CityID     *string `json:"city_id"`
	ProvinceID *string `json:"province_id"`
	RegionID   *string `json:"region_id"`
}

// Resolved holds the address relationships. Missing rows have zero values,
// matching the PHP trait's withDefault behavior.
type Resolved struct {
	Street   string
	Barangay Barangay
	City     City
	Province Province
	Region   Region
}

// String formats the address with the same punctuation as the PHP accessor.
func (a Resolved) String() string {
	return fmt.Sprintf("%s %s, %s, %s", a.Street, a.Barangay.Name, a.City.Name, a.Province.Name)
}

// Resolve loads each relationship by its own key using the configured tables.
func (a HasAddress) Resolve(ctx context.Context) (Resolved, error) {
	if err := ctx.Err(); err != nil {
		return Resolved{}, err
	}
	t := From(ctx).cfg.Tables
	var out Resolved
	if a.Street != nil {
		out.Street = *a.Street
	}
	for _, rel := range []struct {
		table, column string
		id            *string
		dst           any
	}{
		{t.Regions, "region_id", a.RegionID, &out.Region},
		{t.Provinces, "province_id", a.ProvinceID, &out.Province},
		{t.Cities, "city_id", a.CityID, &out.City},
		{t.Barangays, "code", a.BarangayID, &out.Barangay},
	} {
		if rel.id == nil {
			continue
		}
		err := db.Table(rel.table).WhereEq(rel.column, *rel.id).FirstInto(ctx, rel.dst)
		if err != nil && !db.IsNotFound(err) {
			return Resolved{}, err
		}
	}
	return out, nil
}

// Address resolves and formats the model's address.
func (a HasAddress) Address(ctx context.Context) (string, error) {
	resolved, err := a.Resolve(ctx)
	if err != nil {
		return "", err
	}
	return resolved.String(), nil
}
