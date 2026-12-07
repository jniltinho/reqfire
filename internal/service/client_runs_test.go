package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

func runFixture(t *testing.T, s *Service, n int, url string, mk func(i int) apiclient.Draft) uint {
	t.Helper()
	coll, err := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemCollection, Name: "C"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		d := mk(i)
		if _, err := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemREST, Name: "R" + two(i), ParentID: &coll.ID, Request: &d}); err != nil {
			t.Fatal(err)
		}
	}
	return coll.ID
}

func two(i int) string { return string(rune('0'+i/10)) + string(rune('0'+i%10)) }

func TestRunLoginThenProfile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/login" {
			_, _ = w.Write([]byte(`{"token":"t-42"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer t-42" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{"name":"Ana"}`))
	}))
	defer srv.Close()
	s := clientSvc(t)
	env, err := s.SaveEnvironment(0, EnvInput{Name: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	coll := runFixture(t, s, 2, srv.URL, func(i int) apiclient.Draft {
		if i == 0 {
			return apiclient.Draft{Method: "POST", URL: srv.URL + "/login", Captures: []apiclient.Capture{{Var: "token", From: "json", Path: "token"}}}
		}
		return apiclient.Draft{Method: "GET", URL: srv.URL + "/me", Auth: apiclient.Auth{Type: apiclient.AuthBearer, Token: "{{token}}"},
			Checks: []apiclient.Check{{Kind: "status", Op: "equals", Value: "200"}}}
	})
	v, err := s.ClientRunStart(operator, CollRunInput{ItemID: coll, EnvID: env.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClientRunStart(operator, CollRunInput{ItemID: coll}); err == nil || !strings.Contains(err.Error(), v.ID) {
		t.Fatalf("second run should be refused naming the first: %v", err)
	}
	var seen int
	res, err := s.ClientRunExec(context.Background(), operator, v.ID, func(RunStep) { seen++ })
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != RunDone || res.Passed != 2 || seen != 2 {
		t.Fatalf("run: %+v", res)
	}
	var n int64
	s.DB.Model(&model.Event{}).Where("action = ?", "client.send").Count(&n)
	if n != 2 {
		t.Fatalf("%d audit entries, want one per step", n)
	}
}

func TestRunStops(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/slow" {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}
	}))
	defer srv.Close()
	defer close(release)
	s := clientSvc(t)

	// stop after the 4th result, nothing in flight
	coll := runFixture(t, s, 10, srv.URL, func(i int) apiclient.Draft { return apiclient.Draft{Method: "GET", URL: srv.URL + "/fast"} })
	v, _ := s.ClientRunStart(operator, CollRunInput{ItemID: coll})
	res, _ := s.ClientRunExec(context.Background(), operator, v.ID, func(st RunStep) {
		if st.Index == 3 {
			_, _ = s.ClientRunStop(operator, v.ID)
			// stopped but not unwound yet: a second run must wait
			if _, err := s.ClientRunStart(operator, CollRunInput{ItemID: coll}); err == nil || !strings.Contains(err.Error(), "stopping") {
				t.Errorf("a run started over a stopping one: %v", err)
			}
		}
	})
	if v3, err := s.ClientRunStart(operator, CollRunInput{ItemID: coll}); err != nil {
		t.Fatalf("after the stop unwound: %v", err)
	} else {
		_, _ = s.ClientRunStop(operator, v3.ID)
	}
	if res.Done != 4 || res.Status != RunStopped || hits.Load() != 4 || !strings.Contains(res.Note, "4 of 10") {
		t.Fatalf("stop midway: %+v hits=%d", res, hits.Load())
	}

	// stop while the 5th waits: the 6th is never sent
	hits.Store(0)
	coll2 := runFixture(t, s, 10, srv.URL, func(i int) apiclient.Draft {
		if i == 4 {
			return apiclient.Draft{Method: "GET", URL: srv.URL + "/slow"}
		}
		return apiclient.Draft{Method: "GET", URL: srv.URL + "/fast"}
	})
	v2, err := s.ClientRunStart(operator, CollRunInput{ItemID: coll2})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for hits.Load() < 5 {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
		_, _ = s.ClientRunStop(operator, v2.ID)
	}()
	res2, _ := s.ClientRunExec(context.Background(), operator, v2.ID, nil)
	if res2.Done != 4 || hits.Load() != 5 {
		t.Fatalf("stop during the 5th: %+v hits=%d", res2, hits.Load())
	}
}

func TestRunStopOnFirstFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	s := clientSvc(t)
	coll := runFixture(t, s, 5, srv.URL, func(i int) apiclient.Draft {
		p := "/ok"
		if i == 1 {
			p = "/bad"
		}
		return apiclient.Draft{Method: "GET", URL: srv.URL + p, Checks: []apiclient.Check{{Kind: "status", Op: "equals", Value: "2xx"}}}
	})
	v, _ := s.ClientRunStart(operator, CollRunInput{ItemID: coll, StopOnFailure: true})
	res, _ := s.ClientRunExec(context.Background(), operator, v.ID, nil)
	if res.Done != 2 || res.Failed != 1 || !strings.Contains(res.Note, "R01") || !strings.Contains(res.Note, "status") {
		t.Fatalf("stop on failure: %+v", res)
	}
}
