package importer

import (
	"testing"
	"time"
)

// Synthetic fixture in the shape of a request file.
const sample = `https://api.example.org/orders/v1
{ "order": { "partner": "X" }, "n": 1 }


https://api.example.org/search/v1
{
    "query": { "card": "0000" }
}

https://api.example.org/auth/v1
{ "a": 1, }

https://api.example.org/extension/v1
{ "extension": {} }
`

func TestParseRequests(t *testing.T) {
	bs := ParseRequests([]byte(sample))
	if len(bs) != 4 {
		t.Fatalf("%d blocks", len(bs))
	}
	want := []string{"orders-v1", "search-v1", "auth-v1", "extension-v1"}
	for i, b := range bs {
		if b.Name != want[i] || b.Method != "POST" {
			t.Fatalf("block %d: %+v", i, b)
		}
	}
	if bs[2].Error == "" || bs[0].Error != "" || bs[1].Error != "" || bs[3].Error != "" {
		t.Fatalf("errors: %q %q %q %q", bs[0].Error, bs[1].Error, bs[2].Error, bs[3].Error)
	}
	if bs[1].Line != 5 {
		t.Fatalf("line %d", bs[1].Line)
	}
}

func TestCookies(t *testing.T) {
	cs, err := ParseCookies([]byte(`[{"name":"a","value":"1","domain":".example.org","path":"/"},
		{"name":"b","value":"2","domain":"logs.example.org","hostOnly":true,"path":"/_dashboards","expirationDate":1}]`))
	if err != nil {
		t.Fatal(err)
	}
	if !cs[0].Matches("https://api.example.org/x") || cs[1].Matches("https://api.example.org/_dashboards") {
		t.Fatal("domain match")
	}
	if !cs[1].Matches("https://logs.example.org/_dashboards/api") || cs[1].Matches("https://logs.example.org/other") {
		t.Fatal("path match")
	}
	if !cs[1].Expired(time.Now()) || cs[0].Expired(time.Now()) {
		t.Fatal("expiry")
	}
	if Header(cs) != "a=1; b=2" || Domain(cs[1:]) != "logs.example.org" {
		t.Fatal(Header(cs), Domain(cs))
	}
	if _, err := ParseCookies([]byte(`{"x":1}`)); err == nil {
		t.Fatal("object accepted")
	}
}
