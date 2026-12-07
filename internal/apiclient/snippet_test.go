package apiclient

import (
	"testing"
)

func TestHTTPieSnippetGolden(t *testing.T) {
	src := &Source{Draft: Draft{Method: "POST", URL: "http://127.0.0.1/users", Body: Body{Type: BodyJSON, Raw: `{"name":"ana","age":30}`}}}
	p, err := Prepare(src, Limits{RequestBytes: 1 << 20, MaxTimeoutMS: 1000}, Policy{Targets: []string{"127.0.0.1"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Snippet("httpie", p, src.Draft)
	if err != nil {
		t.Fatal(err)
	}
	if want := "http POST 'http://127.0.0.1/users' name=ana age:=30"; got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}
