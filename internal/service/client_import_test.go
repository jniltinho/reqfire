package service

import (
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

func TestImportAndExport(t *testing.T) {
	s := clientSvc(t)
	r, err := s.ClientImport(operator, ClientImportInput{Text: "curl -H 'Authorization: Bearer live-token' https://127.0.0.1/a\nhttp PUT 127.0.0.1/items/7 name=box qty:=3"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Requests != 2 || r.CollectionID == 0 {
		t.Fatalf("%+v", r)
	}
	tree, _ := s.CollectionTree(r.CollectionID)
	var got *apiclient.Draft
	for _, x := range tree {
		if x.Kind == model.ItemREST && x.Request.Method == "GET" {
			got = x.Request
		}
	}
	if got == nil || got.Auth.Type != "bearer" || !got.Auth.Stored {
		t.Fatalf("imported token should be stored sealed: %s", mustJSON(t, tree))
	}
	for _, f := range []string{"postman", "hoppscotch"} {
		_, b, err := s.ClientExport(r.CollectionID, f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "live-token") || !strings.Contains(string(b), "bearer") {
			t.Fatalf("%s export leaks or lost the auth type: %s", f, b)
		}
	}
	// Postman with a collection variable → an environment
	r2, err := s.ClientImport(operator, ClientImportInput{Text: `{"info":{"name":"P","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[{"name":"x","request":{"method":"GET","url":"{{base_url}}/x"}}],"variable":[{"key":"base_url","value":"http://127.0.0.1"}]}`})
	if err != nil || len(r2.Environments) != 1 {
		t.Fatal(err, r2)
	}
}
