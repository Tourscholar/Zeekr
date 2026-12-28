package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// Set AMAP_WEB_KEY in the environment to enable Amap reverse
// geocoding and the static-map preview; empty disables both.
var amapWebKey = os.Getenv("AMAP_WEB_KEY")

type placeDetail struct {
	Name    string // nearest POI, e.g. a company or building
	Address string // formatted street address
}

var httpClient = &http.Client{Timeout: 9 * time.Second}

func getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ZeekrLite/0.8.9")
	req.Header.Set("Accept-Language", "zh-CN")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// amapRegeo asks Amap Web reverse geocoding for the nearest POI.
// lat/lon are GCJ-02, as Amap expects.
func amapRegeo(ctx context.Context, lat, lon float64) (placeDetail, error) {
	if amapWebKey == "" {
		return placeDetail{}, fmt.Errorf("no web key")
	}
	u := fmt.Sprintf("https://restapi.amap.com/v3/geocode/regeo?location=%f,%f&extensions=all&radius=1000&poitype=&key=%s",
		lon, lat, url.QueryEscape(amapWebKey))
	var r struct {
		Status    string `json:"status"`
		Info      string `json:"info"`
		Regeocode struct {
			Formatted string `json:"formatted_address"`
			POIs      []struct {
				Name     string `json:"name"`
				Address  string `json:"address"`
				Distance string `json:"distance"`
			} `json:"pois"`
		} `json:"regeocode"`
	}
	if err := getJSON(ctx, u, &r); err != nil {
		return placeDetail{}, err
	}
	if r.Status != "1" {
		return placeDetail{}, fmt.Errorf("amap regeo: %s", r.Info)
	}
	d := placeDetail{Address: strings.TrimSpace(r.Regeocode.Formatted)}
	if len(r.Regeocode.POIs) > 0 {
		d.Name = strings.TrimSpace(r.Regeocode.POIs[0].Name)
	}
	if d.Name == "" && d.Address == "" {
		return placeDetail{}, fmt.Errorf("amap regeo: empty")
	}
	return d, nil
}

// gcjToWGS inverts the GCJ-02 shift for OSM services.
func gcjToWGS(lat, lon float64) (float64, float64) {
	if outsideChina(lat, lon) {
		return lat, lon
	}
	dLat, dLon := gcjDelta(lat, lon)
	return lat - dLat, lon - dLon
}

func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp, dl := (lat2-lat1)*math.Pi/180, (lon2-lon1)*math.Pi/180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

type osmElement struct {
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Center *struct {
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	} `json:"center"`
	Tags map[string]string `json:"tags"`
}

// pickPOI chooses the nearest named place that looks like a premises
// (company, office, building, amenity), skipping roads and admin areas.
func pickPOI(lat, lon float64, els []osmElement) string {
	type cand struct {
		name string
		dist float64
	}
	var cands []cand
	for _, e := range els {
		name := strings.TrimSpace(e.Tags["name"])
		if name == "" || e.Tags["highway"] != "" || e.Tags["boundary"] != "" || e.Tags["place"] != "" {
			continue
		}
		elat, elon := e.Lat, e.Lon
		if e.Center != nil {
			elat, elon = e.Center.Lat, e.Center.Lon
		}
		if elat == 0 && elon == 0 {
			continue
		}
		cands = append(cands, cand{name, haversine(lat, lon, elat, elon)})
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].dist < cands[j].dist })
	if cands[0].dist > 600 {
		return ""
	}
	return cands[0].name
}

// osmPOI finds the nearest named POI around a WGS84 point via Overpass.
func osmPOI(ctx context.Context, lat, lon float64) (string, error) {
	q := fmt.Sprintf(`[out:json][timeout:8];(node(around:500,%f,%f)[name];way(around:500,%f,%f)[name];);out center tags 60;`,
		lat, lon, lat, lon)
	u := "https://overpass-api.de/api/interpreter?data=" + url.QueryEscape(q)
	var r struct {
		Elements []osmElement `json:"elements"`
	}
	if err := getJSON(ctx, u, &r); err != nil {
		return "", err
	}
	name := pickPOI(lat, lon, r.Elements)
	if name == "" {
		return "", fmt.Errorf("no poi nearby")
	}
	return name, nil
}

// osmAddress reverse-geocodes via Nominatim, keeping any POI name.
func osmAddress(ctx context.Context, lat, lon float64) (placeDetail, error) {
	u := fmt.Sprintf("https://nominatim.openstreetmap.org/reverse?format=jsonv2&accept-language=zh-CN&zoom=18&namedetails=1&addressdetails=1&lat=%f&lon=%f", lat, lon)
	var r struct {
		Name    string            `json:"name"`
		Address map[string]string `json:"address"`
	}
	if err := getJSON(ctx, u, &r); err != nil {
		return placeDetail{}, err
	}
	parts := []string{}
	for _, k := range []string{"road", "suburb", "city_district", "city", "town", "county"} {
		if v := strings.TrimSpace(r.Address[k]); v != "" {
			dup := false
			for _, p := range parts {
				if p == v {
					dup = true
				}
			}
			if !dup {
				parts = append(parts, v)
			}
		}
	}
	d := placeDetail{Name: strings.TrimSpace(r.Name), Address: strings.Join(parts, " ")}
	if d.Name == "" && d.Address == "" {
		return placeDetail{}, fmt.Errorf("nominatim: empty")
	}
	return d, nil
}

// lookupPlace resolves a GCJ-02 fix to POI + address, best effort:
// Amap regeo (needs Web key) -> OSM nearest POI + Nominatim address.
func lookupPlace(lat, lon float64) (placeDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	if d, err := amapRegeo(ctx, lat, lon); err == nil {
		return d, nil
	}
	wlat, wlon := gcjToWGS(lat, lon)
	var d placeDetail
	if name, err := osmPOI(ctx, wlat, wlon); err == nil {
		d.Name = name
	}
	if addr, err := osmAddress(ctx, wlat, wlon); err == nil {
		d.Address = addr.Address
		if d.Name == "" {
			d.Name = addr.Name
		}
	}
	if d.Name == "" && d.Address == "" {
		return placeDetail{}, fmt.Errorf("place lookup failed")
	}
	return d, nil
}
