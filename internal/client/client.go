// Package client calls a running console's API with an API token (the CLI's remote mode).
package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is one console.
type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

// New makes a client; base is the console URL (https://host:port).
func New(base, token string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

// Problem is an API error.
type Problem struct {
	Status int    `json:"status"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Errors []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"errors"`
}

func (p *Problem) Error() string {
	msg := p.Title
	if p.Detail != "" {
		msg = p.Detail
	}
	for _, e := range p.Errors {
		msg += fmt.Sprintf("\n  %s: %s", e.Field, e.Message)
	}
	return fmt.Sprintf("%s (HTTP %d)", msg, p.Status)
}

// Raw sends a request and returns the body.
func (c *Client) Raw(method, path string, in any) ([]byte, error) {
	return c.RawContext(context.Background(), method, path, in)
}

// RawContext is Raw ending when ctx ends (the request in flight is cut).
func (c *Client) RawContext(ctx context.Context, method, path string, in any) ([]byte, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+"/api"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		p := &Problem{Status: res.StatusCode}
		if json.Unmarshal(b, p) != nil || p.Title == "" {
			p.Title = http.StatusText(res.StatusCode)
		}
		return nil, p
	}
	return b, nil
}

// Do sends a request and decodes the JSON answer into out (when not nil).
func (c *Client) Do(method, path string, in, out any) error {
	b, err := c.Raw(method, path, in)
	if err != nil {
		return err
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// MaxStreamLine bounds one line of a streamed answer.
const MaxStreamLine = 16 << 20

// Stream sends a request whose answer is NDJSON and calls each with every line as it arrives (before the stream
// ends). each returning an error stops reading. A request in progress ends when ctx ends.
func (c *Client) Stream(ctx context.Context, method, path string, in any, each func(line []byte) error) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+"/api"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/x-ndjson")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// a stream lasts as long as the work it reports: no overall timeout, ctx ends it
	hc := *c.HTTP
	hc.Timeout = 0
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		p := &Problem{Status: res.StatusCode}
		if json.Unmarshal(b, p) != nil || p.Title == "" {
			p.Title = http.StatusText(res.StatusCode)
		}
		return p
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64<<10), MaxStreamLine)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := each(line); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("the stream broke: %w", err)
	}
	return nil
}
