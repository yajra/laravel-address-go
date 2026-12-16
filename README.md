# Philippine Address for Laravel for Go

A native Go port of [yajra/laravel-address](https://github.com/yajra/laravel-address/tree/c44c86a83b1a8dd03f4c5d2bf2af52de0380d8a1). Requires Go 1.27 and Laravel for Go v0.3.0.

## Installation

For local development, clone this repository beside your application. From the application directory run

```sh
go mod edit -replace go.yajrabox.com/address=../laravel-address-go
go get go.yajrabox.com/address@v0.0.0
```

Add the import and package to the existing registration in `bootstrap/app.go`. Keep the application's database driver, middleware and other packages.

```go
import "go.yajrabox.com/address"

// Inside laravel.Options
Packages: []laravel.Package{address.New()},
```

Run the registered migrations, then seed empty tables once.

```sh
laravel migrate
laravel db:seed address:psgc
```

The seeder uses the **Philippine Statistics Authority (PSA)** [Philippine Standard Geographic Code](https://psa.gov.ph/classification/psgc/) publication for Q1 2026. See [the snapshot notes](data/README.md) for provenance and regeneration. A duplicate code fails the import and rolls back the new rows. Existing data is never truncated.

If your app shares the PHP package's migrated database, set `ADDRESS_MIGRATIONS=false` and skip seeding populated tables. Use `ADDRESS_PUBLICATION_PATH` to read a compatible XLSX workbook at seed time. `ADDRESS_PUBLICATION_SHEET` is one-based and defaults to 4, counting hidden sheets.

## License

The Go code is distributed under the [MIT license](LICENSE.md). Geographic data is provided by the Philippine Statistics Authority.
