package address_test

import (
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.yajrabox.com/address"
)

func TestFormInHostView(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{address.New()},
		Views:    fstest.MapFS{"edit.html": {Data: []byte(`<form>{{template "address::form" .}}</form>`)}},
		Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
			r.Get("/edit", func(r *web.Request) *web.Response {
				return web.View("edit", address.HasAddress{
					Street: new(`A "quoted" <street>`), RegionID: new("13"), ProvinceID: new("13806"), CityID: new("1380602"), BarangayID: new("1380602001"),
				})
			})
			r.Get("/invalid", func(r *web.Request) *web.Response {
				r.Session().FlashInput(map[string]any{"region_id": "01", "province_id": "01028", "city_id": "0102801", "barangay_id": "0102801001", "street": `</input><script>alert(1)</script>`})
				return web.Redirect("/edit").WithError("street", "Street <missing>")
			})
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "ADDRESS_PREFIX": "/lookups"}), laraveltest.RefreshDatabase)
	err := db.Table("regions").Insert(c.Context(),
		db.Values{"region_id": "13", "code": "1300000000", "name": "NCR", "correspondence_code": "130000000"},
		db.Values{"region_id": "01", "code": "0100000000", "name": "Region <One>", "correspondence_code": "010000000"})
	if err != nil {
		t.Fatal(err)
	}
	page := c.Get("/edit").AssertOK()
	for _, want := range []string{`data-prefix="/lookups"`, `value="13" selected`, `data-selected="13806"`, `data-selected="1380602"`, `data-selected="1380602001"`, `A &#34;quoted&#34; &lt;street&gt;`, `Region &lt;One&gt;`, "/vendor/address/address.js?id="} {
		if !strings.Contains(page.Body, want) {
			t.Errorf("missing %q from form:\n%s", want, page.Body)
		}
	}
	c.Get("/vendor/address/address.js").AssertOK().AssertSee("AbortController")
	old := c.Get("/invalid").AssertRedirect("/edit").AssertOK()
	for _, want := range []string{`value="01" selected`, `data-selected="01028"`, `data-selected="0102801"`, `data-selected="0102801001"`, `aria-describedby="street-error"`, "Street &lt;missing&gt;", "&lt;script&gt;"} {
		if !strings.Contains(old.Body, want) {
			t.Errorf("missing %q from flashed form:\n%s", want, old.Body)
		}
	}
	if strings.Contains(old.Body, "<script>alert") {
		t.Error("unescaped old input")
	}
}
