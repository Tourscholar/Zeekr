package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// Amap static-map preview for the place card: a real map tile image
// centred on the car (GCJ-02), fetched once per position and cached.
// The Amap logo/watermark baked into the image is kept as-is.

func staticMapKey(lat, lon float64) string {
	return fmt.Sprintf("%.5f,%.5f", lat, lon)
}

func staticMapURL(lat, lon float64) string {
	loc := fmt.Sprintf("%f,%f", lon, lat)
	return "https://restapi.amap.com/v3/staticmap?location=" + loc +
		"&zoom=16&size=520*200&scale=2&markers=mid,,A:" + loc +
		"&key=" + url.QueryEscape(amapWebKey)
}

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// fetchStaticMap downloads the preview PNG. Amap reports errors as JSON
// with HTTP 200, so the PNG signature is the real success check.
func fetchStaticMap(ctx context.Context, lat, lon float64) ([]byte, error) {
	if amapWebKey == "" {
		return nil, fmt.Errorf("no web key")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, staticMapURL(lat, lon), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ZeekrLite/0.8.13")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(body, pngMagic) {
		return nil, fmt.Errorf("staticmap: not a png")
	}
	return body, nil
}

// staticMapCache holds the last preview and dedupes in-flight fetches.
// A new fetch is needed only when the (rounded) position changes.
type staticMapCache struct {
	key      string // position the cached PNG belongs to
	png      []byte
	fetching string // position currently being fetched, "" when idle
}

func (c *staticMapCache) needFetch(lat, lon float64) bool {
	k := staticMapKey(lat, lon)
	return k != c.key && k != c.fetching
}

func (c *staticMapCache) begin(lat, lon float64) {
	c.fetching = staticMapKey(lat, lon)
}

// finish records a fetch result; returns the PNG to show (nil = fallback).
// A failed fetch for a moved car drops the stale image rather than
// showing the wrong place.
func (c *staticMapCache) finish(lat, lon float64, png []byte, err error) []byte {
	k := staticMapKey(lat, lon)
	if c.fetching == k {
		c.fetching = ""
	}
	if err == nil && len(png) > 0 {
		c.key, c.png = k, png
		return c.png
	}
	if c.key != k {
		c.key, c.png = "", nil
	}
	return c.png
}
