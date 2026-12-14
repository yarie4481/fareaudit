package checks

import (
	"testing"
	"time"

	"github.com/yarie4481/fareaudit/internal/tariff"
)

func TestFareFromDistance(t *testing.T) {
	fare := tariff.FareFromDistance(10000, 600, tariff.DefaultBaseSantim, tariff.DefaultPerKmSantim, tariff.DefaultPerMinSantim)
	// 50 + 10*25 + 10*0.5 = 50 + 250 + 5 = 305 birr = 30500 santim
	if fare != 30500 {
		t.Fatalf("got %d want 30500", fare)
	}
}

func TestGPSJumpDetected(t *testing.T) {
	start := time.Now().UTC()
	trace := []Point{
		{Lat: 8.98, Lng: 38.80, T: start.Unix()},
		{Lat: 9.05, Lng: 38.75, T: start.Add(2 * time.Second).Unix()}, // huge jump in 2s
	}
	in := Input{
		Trace:             trace,
		RecordedDistanceM: 9000,
		RecordedDurationS: 600,
		ChargedFareSantim: 30000,
		ExpectedDistanceM: 9000,
		ExpectedDurationS: 600,
		BaseFareSantim:    tariff.DefaultBaseSantim,
		PerKmSantim:       tariff.DefaultPerKmSantim,
		PerMinSantim:      tariff.DefaultPerMinSantim,
		Thresholds:        DefaultThresholds(),
	}
	rep := Run(in)
	if !rep.Flagged {
		t.Fatal("expected flagged")
	}
	found := false
	for _, r := range rep.Reasons {
		if r == "gps_jump" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected gps_jump reason, got %v", rep.Reasons)
	}
}

func TestCleanTraceDropsJump(t *testing.T) {
	start := time.Now().UTC()
	trace := []Point{
		{Lat: 8.9950, Lng: 38.7993, T: start.Unix()},
		{Lat: 9.1000, Lng: 38.9000, T: start.Add(2 * time.Second).Unix()}, // jump
		{Lat: 8.9960, Lng: 38.8000, T: start.Add(30 * time.Second).Unix()},
		{Lat: 8.9970, Lng: 38.8010, T: start.Add(60 * time.Second).Unix()},
	}
	cleaned := CleanTraceDistance(trace, 150)
	raw := 0.0
	for i := 1; i < len(trace); i++ {
		raw += HaversineM(trace[i-1].Lat, trace[i-1].Lng, trace[i].Lat, trace[i].Lng)
	}
	if float64(cleaned) >= raw {
		t.Fatalf("cleaned %d should be less than raw %.0f", cleaned, raw)
	}
}

func TestDistanceOverFlag(t *testing.T) {
	start := time.Now().UTC()
	trace := BuildLinearTrace(8.995, 38.799, 9.034, 38.752, start, 20, 900)
	in := Input{
		Trace:             trace,
		RecordedDistanceM: 18000,
		RecordedDurationS: 900,
		ChargedFareSantim: tariff.FareFromDistance(18000, 900, 0, 0, 0),
		ExpectedDistanceM: 10000,
		ExpectedDurationS: 600,
		Thresholds:        DefaultThresholds(),
	}
	rep := Run(in)
	found := false
	for _, r := range rep.Reasons {
		if r == "distance" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected distance flag, got %v", rep.Reasons)
	}
	if rep.OverchargeSantim <= 0 {
		t.Fatalf("expected overcharge > 0, got %d", rep.OverchargeSantim)
	}
}
