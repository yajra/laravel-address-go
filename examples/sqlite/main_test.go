package main_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/address-demo/bootstrap"
)

func responseBody(t *testing.T, response *http.Response, err error, status int) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != status {
		t.Fatalf("%s: got %s, want %d, body %.200s", response.Request.URL, response.Status, status, body)
	}
	return string(body)
}

func TestConsumer(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	app, err := bootstrap.New("http://" + server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	server.Config.Handler = app
	server.Start()
	defer server.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	get := func(path string) string {
		t.Helper()
		resp, err := client.Get(server.URL + path)
		return responseBody(t, resp, err, http.StatusOK)
	}
	html := get("/")
	if !strings.Contains(html, `data-selected="0102812001"`) || !strings.Contains(html, "Laoag, Ilocos Norte") {
		t.Fatalf("missing initial form: %.500s", html)
	}
	if !strings.Contains(html, `rel="icon" type="image/svg+xml" href="/pin.svg"`) || !strings.HasPrefix(get("/pin.svg"), "<svg") {
		t.Fatal("missing embedded map pin")
	}
	if script := get("/vendor/address/address.js"); !strings.Contains(script, "AbortController") {
		t.Fatal("missing embedded address script")
	}
	want := `[{"id":2894,"code":"0102801001","name":"Adams","region_id":"01","province_id":"01028","city_id":"0102801","correspondence_code":"012801001"}]`
	for _, path := range []string{"/adams", "/api/address/barangays/0102801"} {
		if got := get(path); got != want {
			t.Fatalf("%s returned %s", path, got)
		}
	}
	resp, err := client.PostForm(server.URL+"/", nil)
	responseBody(t, resp, err, http.StatusForbidden)
	token := regexp.MustCompile(`name="_token" value="([^"]+)"`).FindStringSubmatch(html)
	if len(token) != 2 {
		t.Fatal("missing CSRF token")
	}
	values := url.Values{"_token": {token[1]}, "street": {"<Main> & 1"}, "region_id": {"13"}, "province_id": {"13806"}, "city_id": {"1380602"}, "barangay_id": {"1380602001"}}
	post := func() string {
		t.Helper()
		resp, err := client.PostForm(server.URL+"/", values)
		return responseBody(t, resp, err, http.StatusOK)
	}
	if got := post(); !strings.Contains(got, "&lt;Main&gt; &amp; 1 Barangay 287, Binondo, City of Manila") || strings.Contains(got, "<Main>") {
		t.Error("address preview was wrong or unescaped")
	}
	values.Set("region_id", "01")
	if got := post(); !strings.Contains(got, "Select a barangay in the chosen city") {
		t.Error("mismatched parent accepted")
	}
	values.Set("street", "")
	values.Set("region_id", "13")
	if got := post(); !strings.Contains(got, "Enter a street") || !strings.Contains(got, `data-selected="1380602001"`) || !strings.Contains(got, `value="13" selected`) {
		t.Error("old input or validation error missing")
	}
}
