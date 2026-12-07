package cmd

import (
	"os"
	"testing"

	"github.com/jniltinho/reqfire/internal/apiclient/convert"
	"github.com/jniltinho/reqfire/internal/importer"
	"github.com/jniltinho/reqfire/internal/plan"
)

// The files of examples/ must stay importable.
func TestExamples(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("../examples/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	bs := importer.ParseRequests(read("seed/requests.txt"))
	if len(bs) != 5 {
		t.Fatalf("%d requests", len(bs))
	}
	for _, b := range bs {
		if b.Error != "" {
			t.Fatalf("%s: %s", b.URL, b.Error)
		}
	}
	if _, errs := plan.Parse(read("plan.json")); errs != nil {
		t.Fatal(errs)
	}
	b := read("collection.postman.json")
	res, err := convert.Import(convert.Detect(b), b)
	if err != nil || res.Collection.Requests() != 5 {
		t.Fatalf("collection: %v %+v", err, res)
	}
}
