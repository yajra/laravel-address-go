package address_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.yajrabox.com/address"
	"go.yajrabox.com/address/migrations"
)

type Contact struct {
	ID int64
	address.HasAddress
	Region   *address.Region   `model:"belongs_to,owner_key=region_id"`
	Province *address.Province `model:"belongs_to,owner_key=province_id"`
	City     *address.City     `model:"belongs_to,owner_key=city_id"`
	Barangay *address.Barangay `model:"belongs_to,owner_key=code"`
}

func TestModelAndEagerLoading(t *testing.T) {
	c := newApp(t)
	ctx := c.Context()
	c.Seed(address.Seeder)
	if err := schema.Create(ctx, "contacts", func(b *schema.Blueprint) {
		b.ID()
		migrations.Address(b)
	}); err != nil {
		t.Fatal(err)
	}
	err := db.Table("contacts").Insert(ctx, db.Values{
		"street": "42 Main", "region_id": "01", "province_id": "01028", "city_id": "0102801", "barangay_id": "0102801001",
	})
	if err != nil {
		t.Fatal(err)
	}
	contact, err := model.Query[Contact]().With("region", "province", "city", "barangay").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if contact.Region == nil || contact.Province == nil || contact.City == nil || contact.Barangay == nil {
		t.Fatalf("missing eager-loaded relationship: %+v", contact)
	}
	got, err := contact.Resolve(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Region != *contact.Region || got.Province != *contact.Province || got.City != *contact.City || got.Barangay != *contact.Barangay {
		t.Fatalf("relationships differ from model.With: %+v", got)
	}
	if got.Region.Name != "Region I (Ilocos Region)" || got.Barangay.Code != "0102801001" {
		t.Fatalf("wrong relationships: %+v", got)
	}
	const want = "42 Main Adams, Adams, Ilocos Norte"
	if display, err := contact.Address(ctx); err != nil || display != want || got.String() != want {
		t.Fatalf("address %q, %v", display, err)
	}
}

func TestMissingRelationshipsAndDatabaseErrors(t *testing.T) {
	c := newApp(t)
	ctx := c.Context()
	for _, a := range []address.HasAddress{{}, {RegionID: new("99"), ProvinceID: new("99999"), CityID: new("9999999"), BarangayID: new("9999999999")}} {
		if got, err := a.Address(ctx); err != nil || got != " , , " {
			t.Fatalf("empty: %q, %v", got, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := (address.HasAddress{}).Resolve(canceled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := schema.Drop(ctx, "cities"); err != nil {
		t.Fatal(err)
	}
	if got, err := (address.HasAddress{CityID: new("0102801")}).Address(ctx); err == nil || got != "" {
		t.Fatalf("should propagate database error: %q, %v", got, err)
	}
}
