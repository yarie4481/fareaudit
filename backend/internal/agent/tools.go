package agent

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/yarie4481/fareaudit/internal/checks"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/osrm"
	"github.com/yarie4481/fareaudit/internal/tariff"
	"github.com/yarie4481/fareaudit/internal/weather"
	"gorm.io/gorm"
)

type ToolRuntime struct {
	DB      *gorm.DB
	OSRM    *osrm.Client
	Weather *weather.Client
}

func (t *ToolRuntime) GetTrip(caseID uint) (any, error) {
	var c models.Case
	if err := t.DB.Preload("Trip").First(&c, caseID).Error; err != nil {
		return nil, err
	}
	if c.Trip == nil {
		return nil, fmt.Errorf("case has no trip")
	}
	trip := c.Trip
	return map[string]any{
		"trip_id":              trip.ID,
		"external_id":          trip.ExternalID,
		"recorded_distance_m":  trip.RecordedDistanceM,
		"recorded_duration_s":  trip.RecordedDurationS,
		"charged_fare_santim":  trip.ChargedFareSantim,
		"expected_distance_m":  trip.ExpectedDistanceM,
		"expected_duration_s":  trip.ExpectedDurationS,
		"cleaned_distance_m":   trip.CleanedDistanceM,
		"corrected_fare_santim": trip.CorrectedFareSantim,
		"check_results":        json.RawMessage(trip.CheckResults),
		"pickup":               []float64{trip.PickupLat, trip.PickupLng},
		"dropoff":              []float64{trip.DropoffLat, trip.DropoffLng},
		"started_at":           trip.StartedAt,
		"ended_at":             trip.EndedAt,
	}, nil
}

func (t *ToolRuntime) GetRoute(caseID uint) (any, error) {
	var c models.Case
	if err := t.DB.Preload("Trip").First(&c, caseID).Error; err != nil {
		return nil, err
	}
	if c.Trip == nil {
		return nil, fmt.Errorf("case has no trip")
	}
	trip := c.Trip
	route, err := t.OSRM.Route(trip.PickupLat, trip.PickupLng, trip.DropoffLat, trip.DropoffLng)
	if err != nil {
		// fall back to stored expected values
		return map[string]any{
			"distance_m":        trip.ExpectedDistanceM,
			"duration_s":        trip.ExpectedDurationS,
			"cleaned_distance_m": trip.CleanedDistanceM,
			"source":            "stored_expected",
			"error":             err.Error(),
		}, nil
	}
	trace, _ := checks.ParseTrace(json.RawMessage(trip.GPSTrace))
	cleaned := checks.CleanTraceDistance(trace, 150)
	return map[string]any{
		"distance_m":         route.DistanceM,
		"duration_s":         route.DurationS,
		"cleaned_distance_m": cleaned,
		"source":             "osrm",
	}, nil
}

func (t *ToolRuntime) GetWeather(caseID uint) (any, error) {
	var c models.Case
	if err := t.DB.Preload("Trip").First(&c, caseID).Error; err != nil {
		return nil, err
	}
	if c.Trip == nil {
		return nil, fmt.Errorf("case has no trip")
	}
	w, err := t.Weather.At(c.Trip.PickupLat, c.Trip.PickupLng, c.Trip.StartedAt)
	if err != nil {
		return map[string]any{"rained": false, "error": err.Error()}, nil
	}
	return w, nil
}

func (t *ToolRuntime) GetDriverHistory(caseID uint) (any, error) {
	var c models.Case
	if err := t.DB.First(&c, caseID).Error; err != nil {
		return nil, err
	}
	if c.DriverID == nil {
		return map[string]any{"trips": 0}, nil
	}
	since := time.Now().UTC().Add(-30 * 24 * time.Hour)
	var tripCount, caseCount int64
	t.DB.Model(&models.Trip{}).Where("driver_id = ? AND created_at >= ?", *c.DriverID, since).Count(&tripCount)
	t.DB.Model(&models.Case{}).Where("driver_id = ? AND created_at >= ?", *c.DriverID, since).Count(&caseCount)
	var cases []models.Case
	t.DB.Where("driver_id = ? AND created_at >= ?", *c.DriverID, since).Order("id desc").Limit(10).Find(&cases)
	return map[string]any{
		"driver_id":   *c.DriverID,
		"trips_30d":   tripCount,
		"cases_30d":   caseCount,
		"recent_cases": cases,
	}, nil
}

func (t *ToolRuntime) GetPassengerHistory(caseID uint) (any, error) {
	var c models.Case
	if err := t.DB.First(&c, caseID).Error; err != nil {
		return nil, err
	}
	if c.PassengerID == nil {
		return map[string]any{"trips": 0}, nil
	}
	since := time.Now().UTC().Add(-30 * 24 * time.Hour)
	var tripCount, caseCount int64
	t.DB.Model(&models.Trip{}).Where("passenger_id = ? AND created_at >= ?", *c.PassengerID, since).Count(&tripCount)
	t.DB.Model(&models.Case{}).Where("passenger_id = ? AND created_at >= ?", *c.PassengerID, since).Count(&caseCount)
	return map[string]any{
		"passenger_id": *c.PassengerID,
		"trips_30d":    tripCount,
		"cases_30d":    caseCount,
	}, nil
}

func (t *ToolRuntime) GetPolicy() (any, error) {
	var rules []models.PolicyRule
	if err := t.DB.Where("active = ?", true).Order("code asc").Find(&rules).Error; err != nil {
		return nil, err
	}
	return rules, nil
}

func (t *ToolRuntime) RecalculateFare(distanceM, durationS int, base, perKm, perMin int64) (any, error) {
	fare := tariff.FareFromDistance(distanceM, durationS, base, perKm, perMin)
	return map[string]any{
		"distance_m":   distanceM,
		"duration_s":   durationS,
		"fare_santim":  fare,
		"fare_birr":    tariff.Birr(fare),
	}, nil
}

func ToolDeclarations() []map[string]any {
	return []map[string]any{
		fn("get_trip", "Get trip facts and check results for the current case", map[string]any{"type": "object", "properties": map[string]any{}}),
		fn("get_route", "Get expected route distance/time and cleaned GPS distance", map[string]any{"type": "object", "properties": map[string]any{}}),
		fn("get_weather", "Get rain at the trip start time and place", map[string]any{"type": "object", "properties": map[string]any{}}),
		fn("get_driver_history", "Get driver trips and cases in the last 30 days", map[string]any{"type": "object", "properties": map[string]any{}}),
		fn("get_passenger_history", "Get passenger trips and cases in the last 30 days", map[string]any{"type": "object", "properties": map[string]any{}}),
		fn("get_policy", "Get active company policy rules", map[string]any{"type": "object", "properties": map[string]any{}}),
		fn("recalculate_fare", "Calculate fare from distance and duration using tariff", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"distance_m": map[string]any{"type": "integer"},
				"duration_s": map[string]any{"type": "integer"},
			},
			"required": []string{"distance_m", "duration_s"},
		}),
		fn("propose_resolution", "Finish investigation with cause, policy rule, actions and messages", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"cause":           map[string]any{"type": "string", "description": "gps_fault|detour|fare_mismatch|rain_delay|underpay|unjustified|unclear"},
				"confidence":      map[string]any{"type": "number"},
				"explanation":     map[string]any{"type": "string"},
				"policy_rule":     map[string]any{"type": "string"},
				"passenger_msg":   map[string]any{"type": "string"},
				"driver_msg":      map[string]any{"type": "string"},
				"actions": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"type":   map[string]any{"type": "string"},
							"amount_santim": map[string]any{"type": "integer"},
						},
						"required": []string{"type"},
					},
				},
			},
			"required": []string{"cause", "confidence", "explanation", "policy_rule", "actions", "passenger_msg", "driver_msg"},
		}),
	}
}

func fn(name, desc string, params map[string]any) map[string]any {
	return map[string]any{
		"name":        name,
		"description": desc,
		"parameters":   params,
	}
}
