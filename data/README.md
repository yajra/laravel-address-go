# PSGC snapshot

Source: the **Philippine Statistics Authority (PSA)** [Philippine Standard Geographic Code](https://psa.gov.ph/classification/psgc/), first quarter 2026. The PSA distributes this data without warranty. The user is responsible for its interpretation and use.

The [workbook shipped in the PHP package](https://github.com/yajra/laravel-address/blob/c44c86a83b1a8dd03f4c5d2bf2af52de0380d8a1/database/seeders/publication/PSGC-1Q-2026-Publication-Datafile.xlsx) has SHA-256 `d428af908d1670dd5c65b5613423653f18fc0b397cec82ec934637e1c2e5738e`.

The compressed, headerless CSV contains all 43,768 rows in worksheet order. The fields are `10-digit PSGC`, `Name`, `Correspondence Code`, `Geographic Level` and `City Class`. Keep these as strings, including empty correspondence codes and leading zeros. The importer applies the same classification rules to the snapshot and custom workbooks.

To regenerate and compare the snapshot from the repository root, run

```sh
publication=../laravel-address/database/seeders/publication/PSGC-1Q-2026-Publication-Datafile.xlsx
go run ./internal/snapshot "$publication" > /tmp/psgc.csv.gz
cmp /tmp/psgc.csv.gz data/psgc-1q-2026.csv.gz
ADDRESS_TEST_WORKBOOK="$publication" go test -count=1 -run '^TestPSGC$' .
```

The PHP seeder at `c44c86a` produces 18 regions, 118 province entries, 1,655 city entries and 42,010 barangays on SQLite. NCR cities and municipalities and highly urbanized cities also appear in the province selector. Manila is a province entry with 14 submunicipalities in the city selector. The totals describe the lookup tables, not the number of administrative provinces or cities.
