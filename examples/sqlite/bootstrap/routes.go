package bootstrap

import (
	_ "embed"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.yajrabox.com/address"
)

//go:embed pin.svg
var pin string

func routes(router *routing.Router, _ *config.Config) {
	router.Get("/pin.svg", func(*web.Request) *web.Response {
		return web.Text(pin).WithHeader("Content-Type", "image/svg+xml")
	})
	router.Get("/", func(r *web.Request) *web.Response {
		return preview(r, address.HasAddress{
			RegionID: new("01"), ProvinceID: new("01028"), CityID: new("0102812"),
			BarangayID: new("0102812001"), Street: new("18 Rizal Street"),
		})
	})
	router.Post("/", func(r *web.Request) *web.Response {
		fields, err := r.Bind[address.HasAddress]()
		if err != nil {
			return web.Fail(err)
		}
		if fields.Street == nil || strings.TrimSpace(*fields.Street) == "" {
			return web.Redirect("/").WithInput().WithError("street", "Enter a street to preview the address.")
		}
		return preview(r, fields)
	})
	router.Get("/adams", Adams)
}

// Adams is the direct service call from the package README.
func Adams(r *web.Request) *web.Response {
	rows, err := address.From(r).BarangaysByCity(r, "0102801")
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(rows)
}

func preview(r *web.Request, fields address.HasAddress) *web.Response {
	resolved, err := fields.Resolve(r)
	if err != nil {
		return web.Fail(err)
	}
	b := resolved.Barangay
	if b.ID == 0 || b.RegionID != resolved.Region.RegionID || b.ProvinceID != resolved.Province.ProvinceID || b.CityID != resolved.City.CityID {
		return web.Redirect("/").WithInput().WithError("barangay_id", "Select a barangay in the chosen city, province and region.")
	}
	return web.View("index", struct {
		Fields   address.HasAddress
		Location address.Resolved
	}{fields, resolved}).WithHeader("Cache-Control", "no-store")
}
