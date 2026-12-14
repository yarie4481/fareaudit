package weather

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

type HourWeather struct {
	Time          time.Time `json:"time"`
	Precipitation float64   `json:"precipitation_mm"`
	Rained        bool      `json:"rained"`
}

func New(base string) *Client {
	return &Client{
		BaseURL: base,
		HTTP:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Client) At(lat, lng float64, at time.Time) (HourWeather, error) {
	day := at.UTC().Format("2006-01-02")
	url := fmt.Sprintf("%s/v1/forecast?latitude=%.4f&longitude=%.4f&hourly=precipitation&start_date=%s&end_date=%s&timezone=UTC",
		c.BaseURL, lat, lng, day, day)
	resp, err := c.HTTP.Get(url)
	if err != nil {
		return HourWeather{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return HourWeather{}, fmt.Errorf("open-meteo status %d", resp.StatusCode)
	}
	var payload struct {
		Hourly struct {
			Time          []string  `json:"time"`
			Precipitation []float64 `json:"precipitation"`
		} `json:"hourly"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return HourWeather{}, err
	}
	target := at.UTC().Truncate(time.Hour)
	for i, ts := range payload.Hourly.Time {
		t, err := time.Parse("2006-01-02T15:04", ts)
		if err != nil {
			continue
		}
		if t.Equal(target) || (i == len(payload.Hourly.Time)-1) {
			mm := 0.0
			if i < len(payload.Hourly.Precipitation) {
				mm = payload.Hourly.Precipitation[i]
			}
			return HourWeather{Time: t, Precipitation: mm, Rained: mm >= 0.2}, nil
		}
		if t.After(target) && i > 0 {
			mm := payload.Hourly.Precipitation[i-1]
			tt, _ := time.Parse("2006-01-02T15:04", payload.Hourly.Time[i-1])
			return HourWeather{Time: tt, Precipitation: mm, Rained: mm >= 0.2}, nil
		}
	}
	return HourWeather{Time: target}, nil
}
