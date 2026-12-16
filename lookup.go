package address

import (
	"context"
	"strings"

	"go.laravel.com/cache"
	"go.laravel.com/db"
)

// Regions lists regions in two-digit code order.
func (s *Service) Regions(ctx context.Context) ([]Region, error) {
	return lookup[Region](ctx, s, s.cfg.Tables.Regions, "region_id")
}

// Provinces lists all province options in publication order.
func (s *Service) Provinces(ctx context.Context) ([]Province, error) {
	return lookup[Province](ctx, s, s.cfg.Tables.Provinces, "id")
}

// ProvincesByRegion lists province options alphabetically for one region.
func (s *Service) ProvincesByRegion(ctx context.Context, regionID string) ([]Province, error) {
	return lookup[Province](ctx, s, s.cfg.Tables.Provinces, "name", region(regionID))
}

// CitiesByProvince lists cities and municipalities alphabetically for a province.
func (s *Service) CitiesByProvince(ctx context.Context, provinceID string) ([]City, error) {
	return lookup[City](ctx, s, s.cfg.Tables.Cities, "name", province(provinceID))
}

// CitiesByRegionAndProvince requires both identifiers to match.
func (s *Service) CitiesByRegionAndProvince(ctx context.Context, regionID, provinceID string) ([]City, error) {
	return lookup[City](ctx, s, s.cfg.Tables.Cities, "name", region(regionID), province(provinceID))
}

// CitiesByRegion lists all cities and municipalities in a region.
func (s *Service) CitiesByRegion(ctx context.Context, regionID string) ([]City, error) {
	return lookup[City](ctx, s, s.cfg.Tables.Cities, "name", region(regionID))
}

// BarangaysByCity lists barangays alphabetically for a city or municipality.
func (s *Service) BarangaysByCity(ctx context.Context, cityID string) ([]Barangay, error) {
	return lookup[Barangay](ctx, s, s.cfg.Tables.Barangays, "name", city(cityID))
}

// BarangaysByRegionProvinceAndCity requires all three identifiers to match.
func (s *Service) BarangaysByRegionProvinceAndCity(ctx context.Context, regionID, provinceID, cityID string) ([]Barangay, error) {
	return lookup[Barangay](ctx, s, s.cfg.Tables.Barangays, "name", region(regionID), province(provinceID), city(cityID))
}

type filter struct {
	column, value string
}

func region(id string) filter   { return filter{"region_id", id} }
func province(id string) filter { return filter{"province_id", id} }
func city(id string) filter     { return filter{"city_id", id} }

func lookup[T any](ctx context.Context, s *Service, table, order string, filters ...filter) ([]T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := db.Table(table).OrderBy(order)
	key := "address:" + table
	useCache := s.cacheable(ctx)
	for _, f := range filters {
		query = query.WhereEq(f.column, f.value)
		// Preserve exact string matching even for malformed route parameters.
		// Only short decimal identifiers may become part of a shared cache key.
		if len(f.value) > 7 || strings.Trim(f.value, "0123456789") != "" {
			useCache = false
		}
		key += ":" + f.column + "=" + f.value
	}
	if !useCache {
		return query.Get[T](ctx)
	}
	if rows, ok, err := cache.Get[[]T](ctx, key); err != nil || ok {
		return rows, err
	}
	rows, err := query.Get[T](ctx)
	// Misses should not outlive the initial import or accumulate for arbitrary IDs.
	if err == nil && len(rows) > 0 {
		err = cache.Put(ctx, key, rows, s.cfg.CacheTTL)
	}
	return rows, err
}

func (s *Service) cacheable(ctx context.Context) bool {
	// Do not leak uncommitted data or reuse a default connection's results
	// for a tenant that has selected a named database.
	if s.cfg.CacheTTL == 0 || db.InTransaction(ctx) {
		return false
	}
	for _, name := range s.namedConnections {
		if db.From(db.Connection(ctx, name)).Pool() == db.From(ctx).Pool() {
			return false
		}
	}
	return true
}
