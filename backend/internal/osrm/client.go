package osrm

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
	mu      sync.Mutex
	cache   map[string]Route
}

type Route struct {
	DistanceM int       `json:"distance_m"`
	DurationS int       `json:"duration_s"`
	Geometry  [][]float64 `json:"geometry"` // [lng,lat]
}

func New(base string) *Client {
	return &Client{
		BaseURL: base,
		HTTP:    &http.Client{Timeout: 20 * time.Second},
		cache:   map[string]Route{},
	}
}

func (c *Client) Route(aLat, aLng, bLat, bLng float64) (Route, error) {
	key := fmt.Sprintf("%.5f,%.5f;%.5f,%.5f", aLng, aLat, bLng, bLat)
	c.mu.Lock()
	if r, ok := c.cache[key]; ok {
		c.mu.Unlock()
		return r, nil
	}
	c.mu.Unlock()

	url := fmt.Sprintf("%s/route/v1/driving/%s?overview=full&geometries=geojson", c.BaseURL, key)
	resp, err := c.HTTP.Get(url)
	if err != nil {
		return Route{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Route{}, fmt.Errorf("osrm status %d", resp.StatusCode)
	}
	var payload struct {
		Code   string `json:"code"`
		Routes []struct {
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
			Geometry struct {
				Coordinates [][]float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"routes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return Route{}, err
	}
	if payload.Code != "Ok" || len(payload.Routes) == 0 {
		return Route{}, fmt.Errorf("osrm code %s", payload.Code)
	}
	r := Route{
		DistanceM: int(payload.Routes[0].Distance),
		DurationS: int(payload.Routes[0].Duration),
		Geometry:  payload.Routes[0].Geometry.Coordinates,
	}
	c.mu.Lock()
	c.cache[key] = r
	c.mu.Unlock()
	return r, nil
}
