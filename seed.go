package address

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.yajrabox.com/address/internal/psgc"
)

// Seeder is the name registered for db:seed and App.Seed.
const Seeder = "address:psgc"

//go:embed data/psgc-1q-2026.csv.gz
var snapshot []byte

func (s *Service) publication(ctx context.Context) ([]psgc.Record, error) {
	if s.cfg.PublicationPath != "" {
		return psgc.Read(ctx, s.cfg.PublicationPath, s.cfg.PublicationSheet)
	}
	in, err := gzip.NewReader(bytes.NewReader(snapshot))
	if err != nil {
		return nil, err
	}
	defer in.Close()
	reader := csv.NewReader(in)
	reader.FieldsPerRecord = 5
	reader.ReuseRecord = true
	var records []psgc.Record
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fields, err := reader.Read()
		if err == io.EOF {
			return records, nil
		}
		if err != nil {
			return nil, err
		}
		records = append(records, psgc.Record{
			Code: fields[0], Name: fields[1], Correspondence: fields[2], Level: fields[3], Class: fields[4],
		})
	}
}

// Seed inserts the configured publication into empty tables in one transaction.
// Like the original seeder, a duplicate code is an error, never an overwrite.
func (s *Service) Seed(ctx context.Context) error {
	records, err := s.publication(ctx)
	if err != nil {
		return fmt.Errorf("address: read PSGC publication: %w", err)
	}
	t := s.cfg.Tables
	rows := make(map[string][]db.Values)
	for i, r := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(r.Code) != 10 || strings.Trim(r.Code, "0123456789") != "" {
			return fmt.Errorf("address: invalid 10-digit PSGC %q on data row %d", r.Code, i+1)
		}
		r.Name = strings.Trim(r.Name, " \t\n\r\x00\v")
		region := r.Code[:2]
		add := func(table, name string) {
			values := db.Values{
				"code": r.Code, "correspondence_code": r.Correspondence,
				"name": name, "region_id": region,
			}
			if table != t.Regions {
				values["province_id"] = r.Code[:5]
			}
			if table == t.Cities || table == t.Barangays {
				values["city_id"] = r.Code[:7]
			}
			rows[table] = append(rows[table], values)
		}
		// NCR cities and municipalities and all highly urbanized cities
		// also occupy the province level, with their original names.
		if (region == "13" && (r.Level == "City" || r.Level == "Mun")) || (r.Level == "City" && r.Class == "HUC") {
			add(t.Provinces, r.Name)
		}
		switch r.Level {
		case "Reg":
			add(t.Regions, r.Name)
		case "Prov", "Dist", "":
			add(t.Provinces, r.Name)
		case "Bgy":
			add(t.Barangays, r.Name)
		default:
			// Manila is represented by its submunicipalities.
			if r.Code != "1380600000" {
				add(t.Cities, strings.ReplaceAll(r.Name, "City of ", ""))
			}
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, table := range []string{t.Regions, t.Provinces, t.Cities, t.Barangays} {
			for batch := range slices.Chunk(rows[table], 500) {
				if err := db.Table(table).Insert(ctx, batch...); err != nil {
					return fmt.Errorf("address: seed %s: %w", table, err)
				}
			}
		}
		return nil
	})
}
