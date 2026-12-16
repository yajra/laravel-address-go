package address_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.yajrabox.com/address"
)

// TestPublicationLookups walks every parent in the PHP workbook, in ID order.
// For each digest, concatenate relative path, LF, unescaped JSON array, LF.
// The reference used the actual PHP routes and the two repository-only queries
// at c44c86a. This avoids storing another 13 MB of geographic data.
func TestPublicationLookups(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{address.New()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))
	c.Command("migrate").AssertSuccessful()
	c.Command("db:seed address:psgc").AssertSuccessful()
	c = c.ActingAs(&User{ID: 1})
	api, repos := sha256.New(), sha256.New()
	get := func(path string) {
		t.Helper()
		res := c.GetJSON("/api/address/"+path).AssertOK().AssertHeader("Content-Type", "application/json")
		fmt.Fprintln(api, path)
		fmt.Fprintln(api, res.Body)
	}
	enc := json.NewEncoder(repos)
	enc.SetEscapeHTML(false)
	record := func(path string, rows any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		fmt.Fprintln(repos, path)
		if err := enc.Encode(rows); err != nil {
			t.Fatal(err)
		}
	}
	ctx := c.Context()
	s := address.From(ctx)
	get("regions")
	get("provinces")
	for _, r := range parents[address.Region](t, c, "regions") {
		get("provinces/" + r.RegionID)
		rows, err := s.CitiesByRegion(ctx, r.RegionID)
		record("cities/"+r.RegionID, rows, err)
	}
	for _, p := range parents[address.Province](t, c, "provinces") {
		get("cities/" + p.ProvinceID)
		get("cities/" + p.RegionID + "/" + p.ProvinceID)
	}
	for _, city := range parents[address.City](t, c, "cities") {
		get("barangays/" + city.CityID)
		rows, err := s.BarangaysByRegionProvinceAndCity(ctx, city.RegionID, city.ProvinceID, city.CityID)
		record("barangays/"+city.RegionID+"/"+city.ProvinceID+"/"+city.CityID, rows, err)
	}
	if got := fmt.Sprintf("%x", api.Sum(nil)); got != "6e0a5af55705b59c65ecc7a91377c484a638441b518d01ad768c1098f967bf9e" {
		t.Errorf("HTTP results differ from PHP: %s", got)
	}
	if got := fmt.Sprintf("%x", repos.Sum(nil)); got != "93e969324a841513883ab7943ecfce8d0e0cc0202e671ed92a89e141710839c9" {
		t.Errorf("repository results differ from PHP: %s", got)
	}
}

func parents[T any](t *testing.T, c *laraveltest.Client, table string) []T {
	t.Helper()
	rows, err := db.Table(table).OrderBy("id").Get[T](c.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
