package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStaticMapURL(t *testing.T) {
	u := staticMapURL(30.1, 120.2)
	for _, want := range []string{
		"https://restapi.amap.com/v3/staticmap?",
		"location=120.200000,30.100000",
		"zoom=16", "size=520*200", "scale=2",
		"markers=mid,,A:120.200000,30.100000",
		"key=",
	} {
		if !strings.Contains(u, want) {
			t.Fatalf("url %q missing %q", u, want)
		}
	}
}

func TestStaticMapCache(t *testing.T) {
	var c staticMapCache
	if !c.needFetch(30.1, 120.2) {
		t.Fatal("empty cache should fetch")
	}
	c.begin(30.1, 120.2)
	if c.needFetch(30.1, 120.2) {
		t.Fatal("in-flight fetch should dedupe")
	}
	png := append(append([]byte{}, pngMagic...), 1, 2, 3)
	if got := c.finish(30.1, 120.2, png, nil); string(got) != string(png) {
		t.Fatal("finish should return fetched png")
	}
	if c.needFetch(30.100001, 120.200001) {
		t.Fatal("same rounded position should hit cache")
	}
	if !c.needFetch(30.2, 120.3) {
		t.Fatal("moved car should refetch")
	}
	// Failed refetch after moving drops the stale image.
	if got := c.finish(30.2, 120.3, nil, errors.New("boom")); got != nil {
		t.Fatal("stale preview must not survive a move")
	}
	if !c.needFetch(30.2, 120.3) {
		t.Fatal("failed fetch should retry next time")
	}
}

func TestFetchStaticMapRejectsJSONError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"0","info":"INVALID_USER_KEY"}`))
	}))
	defer srv.Close()
	// Point the fetch at the mock by swapping the transport host via a
	// round-tripper that rewrites the URL.
	old := httpClient
	httpClient = &http.Client{Transport: rewriteTransport{base: srv.URL}}
	defer func() { httpClient = old }()
	if _, err := fetchStaticMap(context.Background(), 30.1, 120.2); err == nil {
		t.Fatal("JSON error body must be rejected")
	}
}

type rewriteTransport struct{ base string }

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u := *req.URL
	base := rt.base
	u.Scheme = "http"
	u.Host = strings.TrimPrefix(base, "http://")
	r2 := req.Clone(req.Context())
	r2.URL = &u
	return http.DefaultTransport.RoundTrip(r2)
}
