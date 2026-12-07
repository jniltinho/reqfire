package convert

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/apiclient"
)

func only(t *testing.T, r *Result) *apiclient.Draft {
	t.Helper()
	if r.Collection == nil || len(r.Collection.Children) != 1 {
		t.Fatalf("want one request: %+v", r)
	}
	return r.Collection.Children[0].Request
}

func TestCurl(t *testing.T) {
	r, err := Import("", []byte(`curl -X POST https://api.example.org/a -H 'Content-Type: application/json' -d '{"x":1}'`))
	if err != nil || r.Format != FormatCurl {
		t.Fatal(err, r)
	}
	d := only(t, r)
	if d.Method != "POST" || d.URL != "https://api.example.org/a" || headerValue(d.Headers, "Content-Type") != "application/json" ||
		d.Body.Type != apiclient.BodyJSON || d.Body.Raw != `{"x":1}` {
		t.Fatalf("%+v", d)
	}
	// continued lines, basic auth, form, bearer header
	r, err = Import("curl", []byte("curl 'https://h/x?a=1' \\\n  -u ana:pw \\\n  --data-urlencode 'q=a b'\ncurl -H 'Authorization: Bearer abc' https://h/y"))
	if err != nil || len(r.Collection.Children) != 2 {
		t.Fatal(err, r)
	}
	a := r.Collection.Children[0].Request
	if a.Auth.Type != "basic" || a.Auth.User != "ana" || a.Body.Type != apiclient.BodyForm || a.Body.Fields[0].Value != "a b" || len(a.Params) != 1 {
		t.Fatalf("%+v", a)
	}
	if b := r.Collection.Children[1].Request; b.Auth.Type != "bearer" || b.Auth.Token != "abc" || len(b.Headers) != 0 {
		t.Fatalf("%+v", b)
	}
}

func TestHTTPie(t *testing.T) {
	r, err := Import("", []byte(`http PUT api.example.org/items/7 X-Trace:1 name=box qty:=3`))
	if err != nil || r.Format != FormatHTTPie {
		t.Fatal(err)
	}
	d := only(t, r)
	if d.Method != "PUT" || d.URL != "http://api.example.org/items/7" || headerValue(d.Headers, "X-Trace") != "1" || d.Body.Raw != `{"name":"box","qty":3}` {
		t.Fatalf("%+v", d)
	}
	d2, files, err := BuildHTTPie("", ":3000/up", []string{`page==2`, `a\:b=c`, `doc@/tmp/x.pdf`, `Empty;`}, false, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if d2.Method != "POST" || d2.URL != "http://localhost:3000/up?page=2" || d2.Body.Type != apiclient.BodyMultipart || len(files) != 1 ||
		d2.Body.Fields[0].Name != "a:b" || headerValue(d2.Headers, "Empty") != "" || len(d2.Headers) != 1 {
		t.Fatalf("%+v %v", d2, files)
	}
	if _, err := ParseItem("novalue"); err == nil {
		t.Fatal("want error")
	}
}

const pmFixture = `{"info":{"name":"Shop","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
"auth":{"type":"bearer","bearer":[{"key":"token","value":"{{token}}"}]},
"item":[
 {"name":"Orders","item":[
   {"name":"List","request":{"method":"GET","header":[{"key":"Accept","value":"application/json"}],"url":{"raw":"{{base_url}}/orders?page=1"}}},
   {"name":"Create","event":[{"listen":"prerequest","script":{"exec":["pm.environment.set('x', 1)"]}}],
    "request":{"method":"POST","header":[],"body":{"mode":"raw","raw":"{\"a\":1}","options":{"raw":{"language":"json"}}},"url":"{{base_url}}/orders"}}]},
 {"name":"Login","request":{"method":"POST","auth":{"type":"basic","basic":[{"key":"username","value":"ana"},{"key":"password","value":"pw"}]},
   "body":{"mode":"urlencoded","urlencoded":[{"key":"a","value":"1"}]},"url":"{{base_url}}/login"}}],
"variable":[{"key":"base_url","value":"https://api.example.org"}]}`

func TestPostman(t *testing.T) {
	r, err := Import("", []byte(pmFixture))
	if err != nil || r.Format != FormatPostman {
		t.Fatal(err)
	}
	c := r.Collection
	if c.Requests() != 3 || c.Auth.Type != "bearer" || c.Children[0].Kind != "folder" || c.Children[0].Children[1].Request.Body.Type != apiclient.BodyJSON {
		t.Fatalf("%s", js(c))
	}
	if !strings.Contains(strings.Join(r.Report, "|"), "Create: the script was skipped") || len(r.Envs) != 1 {
		t.Fatalf("report %v envs %v", r.Report, r.Envs)
	}
	// export keeps the auth type, never a stored or typed secret
	c.Auth = &apiclient.Auth{Type: "bearer", Stored: true}
	c.Children[1].Request.Auth.Password = "pw"
	out, _ := ExportPostman(c)
	if strings.Contains(string(out), `"pw"`) || !strings.Contains(string(out), `"bearer"`) {
		t.Fatalf("export leaks or lost the type: %s", out)
	}
	back, err := Import("", out)
	if err != nil || back.Collection.Requests() != 3 {
		t.Fatal(err)
	}
	hs, _ := ExportHoppscotch(c)
	if strings.Contains(string(hs), `"pw"`) {
		t.Fatal("hoppscotch export leaks")
	}
	again, err := Import("", hs)
	if err != nil || again.Format != FormatHoppscotch || again.Collection.Requests() != 3 {
		t.Fatalf("hoppscotch round trip: %v %s", err, js(again))
	}
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

const oaFixture = `openapi: 3.0.3
info: {title: Pets}
servers: [{url: "https://pets.example.org/v1"}]
paths:
  /pets/{id}:
    get:
      tags: [pets]
      summary: Get a pet
      parameters:
        - {name: id, in: path, required: true, schema: {type: string}}
        - {name: verbose, in: query, schema: {type: boolean, default: false}}
  /pets:
    post:
      tags: [pets]
      operationId: addPet
      requestBody:
        content:
          application/json:
            schema: {$ref: "#/components/schemas/Pet"}
    put:
      requestBody:
        content:
          application/json:
            schema: {$ref: "https://other.example.org/schemas.json#/Pet"}
components:
  schemas:
    Pet:
      type: object
      properties:
        name: {type: string, example: Rex}
        age: {type: integer}
`

func TestOpenAPI(t *testing.T) {
	r, err := Import("", []byte(oaFixture))
	if err != nil || r.Format != FormatOpenAPI {
		t.Fatal(err)
	}
	c := r.Collection
	if c.Requests() != 3 || c.Children[0].Name != "pets" || r.Envs[0].Vars[0].Value != "https://pets.example.org/v1" {
		t.Fatalf("%s", js(r))
	}
	var get, add *apiclient.Draft
	for _, x := range c.Children[0].Children {
		switch x.Name {
		case "Get a pet":
			get = x.Request
		case "addPet":
			add = x.Request
		}
	}
	if get == nil || get.URL != "{{base_url}}/pets/{{id}}?verbose=false" || add == nil || !strings.Contains(add.Body.Raw, `"name": "Rex"`) {
		t.Fatalf("%s", js(c))
	}
	if !strings.Contains(strings.Join(r.Report, "|"), "was not fetched") {
		t.Fatalf("remote $ref not reported: %v", r.Report)
	}
}

func TestLimits(t *testing.T) {
	if _, err := Import("", make([]byte, MaxImport+1)); err == nil {
		t.Fatal("want size refusal")
	}
	if _, err := Import("", []byte("hello")); err == nil {
		t.Fatal("want unknown format")
	}
}

// Imported commands with no authorization of their own inherit the collection's; one that sets it keeps it.
func TestImportedCommandsInheritAuth(t *testing.T) {
	res, err := Import(FormatAuto, []byte("http GET api.test/a\nhttp -a ana:pw GET api.test/b\ncurl -H 'Authorization: Token x' https://api.test/c\ncurl https://api.test/d"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{apiclient.AuthInherit, apiclient.AuthBasic, apiclient.AuthNone}
	if res.Format != FormatHTTPie {
		// a mixed paste is read by the detected format's parser, which takes both kinds of command
		t.Logf("format %s", res.Format)
	}
	kids := res.Collection.Children
	if len(kids) != 4 {
		t.Fatalf("%d items, report %v", len(kids), res.Report)
	}
	for i, w := range append(want, apiclient.AuthInherit) {
		if got := kids[i].Request.Auth.Type; got != w {
			t.Fatalf("item %d auth %q, want %q", i, got, w)
		}
	}
}
