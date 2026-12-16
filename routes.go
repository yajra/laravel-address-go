package address

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (s *Service) routes(router *routing.Router, _ *config.Config) {
	routes := router.Prefix(s.cfg.Prefix).Name("address.").Middleware(s.cfg.Middleware...)
	routes.Get("/regions", func(r *web.Request) *web.Response {
		return response(s.Regions(r))
	}).Name("regions.all")
	routes.Get("/provinces", func(r *web.Request) *web.Response {
		return response(s.Provinces(r))
	}).Name("provinces.all")
	routes.Get("/provinces/{regionId}", func(r *web.Request) *web.Response {
		return response(s.ProvincesByRegion(r, r.PathValue("regionId")))
	}).Name("provinces.region")
	routes.Get("/cities/{provinceId}", func(r *web.Request) *web.Response {
		return response(s.CitiesByProvince(r, r.PathValue("provinceId")))
	}).Name("cities.province")
	routes.Get("/cities/{regionId}/{provinceId}", func(r *web.Request) *web.Response {
		return response(s.CitiesByRegionAndProvince(r, r.PathValue("regionId"), r.PathValue("provinceId")))
	}).Name("cities.region.province")
	routes.Get("/barangays/{cityId}", func(r *web.Request) *web.Response {
		return response(s.BarangaysByCity(r, r.PathValue("cityId")))
	}).Name("barangay.city")
}

func response[T any](rows []T, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(rows)
}
