package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Lines reach the caller while the stream is still open.
func TestStreamLinesArriveBeforeTheEnd(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tk" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		fl := w.(http.Flusher)
		for i := 1; i <= 2; i++ {
			fmt.Fprintf(w, "{\"n\":%d}\n", i)
			fl.Flush()
		}
		<-release // the stream stays open until the test saw both lines
		fmt.Fprintln(w, `{"n":3}`)
	}))
	defer srv.Close()
	c := New(srv.URL, "tk")
	var got []int
	err := c.Stream(context.Background(), "POST", "/x", map[string]int{"a": 1}, func(line []byte) error {
		var v struct{ N int }
		if err := json.Unmarshal(line, &v); err != nil {
			return err
		}
		got = append(got, v.N)
		if v.N == 2 {
			close(release)
		}
		return nil
	})
	if err != nil || fmt.Sprint(got) != "[1 2 3]" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestStreamErrorsAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/bad" {
			w.WriteHeader(409)
			fmt.Fprint(w, `{"status":409,"title":"Conflict","detail":"the run already started"}`)
			return
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	c := New(srv.URL, "tk")
	err := c.Stream(context.Background(), "POST", "/bad", nil, func([]byte) error { return nil })
	if p, ok := err.(*Problem); !ok || p.Status != 409 || p.Detail != "the run already started" {
		t.Fatalf("%v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := c.Stream(ctx, "POST", "/hang", nil, func([]byte) error { return nil }); err == nil {
		t.Fatal("a cancelled stream ended without an error")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("cancel did not end the stream")
	}
}
