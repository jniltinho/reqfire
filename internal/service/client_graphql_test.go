package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

func gqlServer(t *testing.T, introspection bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var in struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
			Operation string         `json:"operationName"`
		}
		if err := json.Unmarshal(b, &in); err != nil || r.Method != "POST" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(in.Query, "__schema") && !introspection:
			_, _ = w.Write([]byte(`{"errors":[{"message":"introspection is disabled"}]}`))
		case strings.Contains(in.Query, "__schema"):
			_, _ = w.Write([]byte(`{"data":{"__schema":{"queryType":{"name":"Query"},"mutationType":null,"subscriptionType":null,"types":[
			 {"kind":"OBJECT","name":"Query","fields":[{"name":"user","args":[{"name":"id","type":{"kind":"NON_NULL","name":null,"ofType":{"kind":"SCALAR","name":"ID"}}}],
			  "type":{"kind":"OBJECT","name":"User"}}]},
			 {"kind":"OBJECT","name":"User","fields":[{"name":"name","args":[],"type":{"kind":"SCALAR","name":"String"}}]},
			 {"kind":"OBJECT","name":"__Type","fields":[]}]}}}`))
		case in.Variables["id"] == "7":
			_, _ = w.Write([]byte(`{"data":{"user":{"name":"Ana"}}}`))
		default:
			_, _ = w.Write([]byte(`{"data":null,"errors":[{"message":"not found"}]}`))
		}
	}))
}

func TestGraphQLSendAndIntrospect(t *testing.T) {
	srv := gqlServer(t, true)
	defer srv.Close()
	s := clientSvc(t)
	d := apiclient.Draft{Kind: model.ItemGraphQL, URL: srv.URL, GraphQL: &apiclient.GraphQL{Query: `query ($id: ID!) { user(id: $id) { name } }`, Variables: `{"id":"7"}`}}
	r, err := s.ClientSend(context.Background(), operator, SendInput{Request: d})
	if err != nil || r.Status != 200 || !strings.Contains(r.Body, `"Ana"`) {
		t.Fatalf("send: %v %+v", err, r)
	}
	d.GraphQL.Variables = `{"id":"9"}`
	r, _ = s.ClientSend(context.Background(), operator, SendInput{Request: d})
	if !strings.Contains(r.Body, `"errors"`) {
		t.Fatalf("errors: %s", r.Body)
	}
	sc, err := s.ClientIntrospect(context.Background(), operator, SendInput{Request: d})
	if err != nil {
		t.Fatal(err)
	}
	if sc.Query != "Query" || len(sc.Types) != 2 || sc.Types[0].Fields[0].Args[0].Type != "ID!" || sc.Types[0].Fields[0].Named != "User" {
		t.Fatalf("schema: %s", mustJSON(t, sc))
	}
	var n int64
	s.DB.Model(&model.Event{}).Where("action = ?", "client.introspect").Count(&n)
	if n != 1 {
		t.Fatalf("introspection audited %d times", n)
	}
}

func TestGraphQLIntrospectionOff(t *testing.T) {
	srv := gqlServer(t, false)
	defer srv.Close()
	s := clientSvc(t)
	_, err := s.ClientIntrospect(context.Background(), operator, SendInput{Request: apiclient.Draft{URL: srv.URL}})
	if err == nil || !strings.Contains(err.Error(), "introspection is disabled") {
		t.Fatalf("want refused introspection, got %v", err)
	}
}
