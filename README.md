# Philippine Address for Laravel for Go

[![CI](https://github.com/yajra/laravel-address-go/actions/workflows/ci.yml/badge.svg)](https://github.com/yajra/laravel-address-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/go.yajrabox.com/address.svg)](https://pkg.go.dev/go.yajrabox.com/address)

A native Go port of [yajra/laravel-address](https://github.com/yajra/laravel-address/tree/c44c86a83b1a8dd03f4c5d2bf2af52de0380d8a1). Requires Go 1.27 and Laravel for Go v0.4.0.

## Installation

Use Address v0.2.x with Laravel v0.4.x. Applications on Laravel v0.3.0 should keep `go.yajrabox.com/address@v0.1.0`.

```sh
go get go.yajrabox.com/address@v0.2
```

Add the import and package to the existing registration in `bootstrap/app.go`. Keep your existing driver, packages and middleware.

```go
import "go.yajrabox.com/address"

// Inside laravel.Options
Packages: []laravel.Package{address.New()},
```

The defaults match the PHP package's `web` and `auth` middleware. Use the application's existing `auth.Session[models.User]{}` in the web group. It supplies the authenticated user for `auth.Authenticate{}`. For public lookups, explicitly set `cfg.Middleware = nil` as shown below.

Run the registered migrations, then seed empty tables once.

```sh
laravel migrate
laravel db:seed address:psgc
```

The seeder uses the **Philippine Statistics Authority (PSA)** [Philippine Standard Geographic Code](https://psa.gov.ph/classification/psgc/) publication for Q1 2026. See [the snapshot notes](data/README.md) for provenance and regeneration. A duplicate code fails the import and rolls back the new rows. Existing data is never truncated.

Laravel's unqualified `db:seed` runs all registered seeders. Set `ADDRESS_REGISTER_SEEDER=false` after importing if the application runs `db:seed` repeatedly. This removes `address:psgc` from the command while keeping `address.From(ctx).Seed(ctx)` available for explicit imports.

If PHP already manages and populates your address tables, use both settings below. The Go app can then run its own migrations and seeders without recreating or repopulating the shared tables.

```dotenv
ADDRESS_MIGRATIONS=false
ADDRESS_REGISTER_SEEDER=false
```

To import a different publication, set `ADDRESS_PUBLICATION_PATH` to a trusted local XLSX file. Select its worksheet with `ADDRESS_PUBLICATION_SHEET`. Use a one-based position (default `4`, counting hidden sheets) or the exact worksheet name, such as `PSGC`. In Go, `cfg.PublicationSheetName` takes precedence over `cfg.PublicationSheet`. Missing sheets, missing required headers and malformed PSGC codes fail the import before any insert.

## Lookups

Pass the request or job context to the service. Use strings for the identifiers so that leading zeros survive. This handler returns the barangays of Adams in Ilocos Norte.

```go
import (
    "go.laravel.com/web"
    "go.yajrabox.com/address"
)

func Adams(r *web.Request) *web.Response {
    rows, err := address.From(r).BarangaysByCity(r, "0102801")
    if err != nil {
        return web.Fail(err)
    }
    return web.JSON(rows)
}
```

```json
[{"id":2894,"code":"0102801001","name":"Adams","region_id":"01","province_id":"01028","city_id":"0102801","correspondence_code":"012801001"}]
```

All routes use GET under `/api/address` by default. Unknown identifiers and mismatched parents return HTTP 200 with `[]`. Send `Accept: application/json` to receive a 401 JSON error for an unauthenticated request.

| Path after the prefix | Route name | Service method |
| --- | --- | --- |
| `/regions` | `address.regions.all` | `Regions(ctx)` |
| `/provinces` | `address.provinces.all` | `Provinces(ctx)` |
| `/provinces/{regionId}` | `address.provinces.region` | `ProvincesByRegion(ctx, regionID)` |
| `/cities/{provinceId}` | `address.cities.province` | `CitiesByProvince(ctx, provinceID)` |
| `/cities/{regionId}/{provinceId}` | `address.cities.region.province` | `CitiesByRegionAndProvince(ctx, regionID, provinceID)` |
| `/barangays/{cityId}` | `address.barangay.city` | `BarangaysByCity(ctx, cityID)` |

Use `CitiesByRegion(ctx, regionID)` or `BarangaysByRegionProvinceAndCity(ctx, regionID, provinceID, cityID)` directly for the two repository queries without a PHP route. Regions sort by region code, the complete province list follows publication order, and filtered lists sort by name using the database collation.

## Configuration

```go
// Example for an explicitly public directory on the web group.
address.New(func(cfg *address.Config) {
    cfg.Prefix = "/directory"
    cfg.Middleware = nil
    cfg.CacheTTL = 0
})
```

- `ADDRESS_PREFIX` controls the full path. Use `cfg.Web = false` for bare routes and supply suitable `cfg.Middleware` for the host's guard.
- `cfg.Tables` maps regions, provinces, cities and barangays to the application's table names for migrations, seeding, lookups and resolution. For example, set `cfg.Tables.Cities = "ph_cities"`.
- `ADDRESS_CACHE_TTL` accepts Go durations such as `24h` or `0` to disable caching. Laravel for Go requires a positive expiry, so populated lists default to 100 years to approximate PHP's permanent cache. The default database and its named alias share the cache. Empty lookups, other connections and open transactions bypass storage. Clear the application cache when replacing an existing publication.

## Model integration

Use `migrations.Address` from `go.yajrabox.com/address/migrations` in a table definition, or call `schema.Alter(ctx, "contacts", migrations.Address)`. For removal use `migrations.DropAddress(ctx, "contacts")`. The street and four indexed identifiers are nullable.

```go
type Contact struct {
    ID int64
    address.HasAddress
}

contact, err := model.Find[Contact](ctx, 1)
if err != nil {
    return err
}
location, err := contact.Resolve(ctx)
if err != nil {
    return err
}
fmt.Println(location.Region.Name, location.String())
```

`contact.Address(ctx)` returns the formatted street, barangay, city and province. Missing relationships use zero values. The full ten-digit barangay code belongs in `barangay_id`. Use the native `model.Query[address.City]()` and other model builders for additional reads on the default tables. For bulk reads declare relationships on the application model and eager-load with `With`, as in [the integration test](address_test.go).

## Cascading form

Include the package view inside the application's own form. Pass an `address.HasAddress` value as `.Fields`, using its zero value for a new record.

```html
<form method="post" action="/contacts">
    {{csrfField}}
    {{template "address::form" .Fields}}
    <button type="submit">Save</button>
</form>
```

The region list comes from the server. The embedded script fetches provinces, cities and barangays with the configured prefix and the current user's cookies. It restores saved selections, respects flashed input and displays field errors. Allow the script under `/vendor/address/` in your asset policy. The form needs no jQuery, bundler or CDN.

To change the markup, override `resources/views/vendor/address/form.html`. The view uses the `addressRegions` and `addressPrefix` helpers. Keep the field names and data attributes if you reuse the script. The host owns validation, saving and authorization for submissions.

## Run the SQLite example

From a checkout of this repository, run

```sh
cd examples/sqlite
GOWORK=off go run .
```

Open [the form](http://127.0.0.1:18427/) or [the Adams JSON handler](http://127.0.0.1:18427/adams). Use `go run . -port 18428` if needed. This example binds to loopback, disables authentication for lookups, and seeds a fresh in-memory database. The preview checks that the selected codes belong together. It does not save submitted addresses.

The example alone uses a relative `replace` for local development. Its [bootstrap](examples/sqlite/bootstrap/app.go) shows registration, migration and seeding.

## Verification

Run these checks from the repository root.

```sh
export GOWORK=off
gofmt -l .
node --check public/address.js
go mod tidy -diff
go mod verify
go vet ./...
go test ./...
go test -race ./...
(cd examples/sqlite && go mod tidy -diff && go mod verify && go vet ./... && go test ./... && go test -race ./...)
python3 -B -m unittest discover -s .github/scripts
```

The SQLite tests compare all 43,801 seeded rows, 1,911 HTTP lookups and 1,673 service lookups with results from the PHP package. They also read a [PHP-created database fixture](testdata/laravel.sql) and import a [two-sheet workbook](testdata/worksheets.xlsx) with uneven row lengths.

To run the database integration test, set `ADDRESS_TEST_DATABASE_URL` to a disposable PostgreSQL, MySQL or MariaDB server URL. The test account needs permission to create a separate test database. Run `go test -count=2 -run '^TestDatabaseDriver$' .` to check repeated imports in isolated transactions.

## Releases

Pushes to `main` and pull requests run CI. Publication is manual. A pushed tag makes that version available to Go consumers.

1. Check the GitHub account and intended commit. From a clean checkout of `main` with full history and tags, preview the first version with `GITHUB_REPOSITORY=yajra/laravel-address-go GOWORK=off REQUESTED_TAG=v0.1.0 python3 -B .github/scripts/release.py plan`. Confirm the module is `go.yajrabox.com/address`. This command only prints a plan.
2. After approval, use **Actions → Publish Go module → Run workflow** on `main`. Enter the first stable tag explicitly, for example `v0.1.0`. For subsequent releases, leave the tag blank to infer it from Conventional Commits or supply a newer compatible version.
3. The workflow tests the selected commit, checks that `main` still points to it, then creates the tag and GitHub Release. Verify the tag's commit, release notes and `go get go.yajrabox.com/address@<tag>` in a separate application without local replacements.

If the tag exists but the GitHub Release is missing, verify the remote tag points to the intended commit. Run the workflow with that exact tag and `sync_only` enabled to create the missing release. Recovery keeps existing tags and published releases intact. Use a fresh version for any code correction.

## License

The Go code is distributed under the [MIT license](LICENSE.md). Geographic data is provided by the Philippine Statistics Authority.
