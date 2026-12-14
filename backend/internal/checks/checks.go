package checks

import (
	"encoding/json"
	"math"
	"time"

	"github.com/yarie4481/fareaudit/internal/tariff"
)

type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
	T   int64   `json:"t"` // unix seconds
}

type Thresholds struct {
	DistancePct        float64 // e.g. 0.25
	DistanceMinM       float64 // e.g. 1000
	GPSJumpKmh         float64 // e.g. 150
	FarePct            float64 // e.g. 0.05
	DurationFactor     float64 // e.g. 2.0
	RainDurationFactor float64 // e.g. 2.5
}

func DefaultThresholds() Thresholds {
	return Thresholds{
		DistancePct:        0.25,
		DistanceMinM:       1000,
		GPSJumpKmh:         150,
		FarePct:            0.05,
		DurationFactor:     2.0,
		RainDurationFactor: 2.5,
	}
}

type Result struct {
	Name    string  `json:"name"`
	Failed  bool    `json:"failed"`
	Detail  string  `json:"detail"`
	Value   float64 `json:"value,omitempty"`
	Limit   float64 `json:"limit,omitempty"`
}

type Report struct {
	Results            []Result `json:"results"`
	Flagged            bool     `json:"flagged"`
	Reasons            []string `json:"reasons"`
	CleanedDistanceM   int      `json:"cleaned_distance_m"`
	CorrectedFareSantim int64   `json:"corrected_fare_santim"`
	ExpectedDistanceM  int      `json:"expected_distance_m"`
	ExpectedDurationS  int      `json:"expected_duration_s"`
	OverchargeSantim   int64    `json:"overcharge_santim"`
}

type Input struct {
	Trace              []Point
	RecordedDistanceM  int
	RecordedDurationS  int
	ChargedFareSantim  int64
	ExpectedDistanceM  int
	ExpectedDurationS  int
	BaseFareSantim     int64
	PerKmSantim        int64
	PerMinSantim       int64
	Rained             bool
	Thresholds         Thresholds
}

func Run(in Input) Report {
	th := in.Thresholds
	if th.DistancePct == 0 {
		th = DefaultThresholds()
	}

	cleaned := CleanTraceDistance(in.Trace, th.GPSJumpKmh)
	correctedDistance := cleaned
	// If distance is too long vs expected and not only GPS noise, use expected for detour.
	// Final cause is decided later by the agent; here we still compute a corrected fare
	// from the more conservative of cleaned vs expected when recorded is high.
	if in.ExpectedDistanceM > 0 && in.RecordedDistanceM > in.ExpectedDistanceM {
		if float64(in.RecordedDistanceM-in.ExpectedDistanceM) > th.DistanceMinM &&
			float64(in.RecordedDistanceM) > float64(in.ExpectedDistanceM)*(1+th.DistancePct) {
			// Prefer expected for overcharge estimate when clearly long.
			if cleaned > in.ExpectedDistanceM+int(th.DistanceMinM) {
				correctedDistance = in.ExpectedDistanceM
			}
		}
	}
	if correctedDistance <= 0 {
		correctedDistance = in.ExpectedDistanceM
	}
	correctedFare := tariff.FareFromDistance(correctedDistance, in.ExpectedDurationS, in.BaseFareSantim, in.PerKmSantim, in.PerMinSantim)

	var results []Result
	var reasons []string

	// Distance check (either direction).
	if in.ExpectedDistanceM > 0 {
		diff := math.Abs(float64(in.RecordedDistanceM - in.ExpectedDistanceM))
		pct := 0.0
		if in.ExpectedDistanceM > 0 {
			pct = diff / float64(in.ExpectedDistanceM)
		}
		failed := pct > th.DistancePct && diff > th.DistanceMinM
		r := Result{
			Name:   "distance",
			Failed: failed,
			Detail: "recorded vs expected distance",
			Value:  pct,
			Limit:  th.DistancePct,
		}
		results = append(results, r)
		if failed {
			reasons = append(reasons, "distance")
		}
	}

	// GPS jump.
	jump := MaxSpeedKmh(in.Trace)
	jumpFailed := jump > th.GPSJumpKmh
	results = append(results, Result{
		Name:   "gps_jump",
		Failed: jumpFailed,
		Detail: "max implied speed between consecutive points",
		Value:  jump,
		Limit:  th.GPSJumpKmh,
	})
	if jumpFailed {
		reasons = append(reasons, "gps_jump")
	}

	// Fare check against tariff on recorded distance/time.
	expectedCharged := tariff.FareFromDistance(in.RecordedDistanceM, in.RecordedDurationS, in.BaseFareSantim, in.PerKmSantim, in.PerMinSantim)
	fareDiffPct := 0.0
	if expectedCharged > 0 {
		fareDiffPct = math.Abs(float64(in.ChargedFareSantim-expectedCharged)) / float64(expectedCharged)
	}
	fareFailed := fareDiffPct > th.FarePct
	results = append(results, Result{
		Name:   "fare",
		Failed: fareFailed,
		Detail: "charged fare vs tariff on recorded trip",
		Value:  fareDiffPct,
		Limit:  th.FarePct,
	})
	if fareFailed {
		reasons = append(reasons, "fare")
	}

	// Duration.
	factor := th.DurationFactor
	if in.Rained {
		factor = th.RainDurationFactor
	}
	durFailed := false
	durRatio := 0.0
	if in.ExpectedDurationS > 0 {
		durRatio = float64(in.RecordedDurationS) / float64(in.ExpectedDurationS)
		durFailed = durRatio > factor
	}
	results = append(results, Result{
		Name:   "duration",
		Failed: durFailed,
		Detail: "recorded duration vs expected",
		Value:  durRatio,
		Limit:  factor,
	})
	if durFailed {
		reasons = append(reasons, "duration")
	}

	overcharge := in.ChargedFareSantim - correctedFare
	if overcharge < 0 {
		overcharge = 0
	}

	return Report{
		Results:             results,
		Flagged:             len(reasons) > 0,
		Reasons:             reasons,
		CleanedDistanceM:    cleaned,
		CorrectedFareSantim: correctedFare,
		ExpectedDistanceM:   in.ExpectedDistanceM,
		ExpectedDurationS:   in.ExpectedDurationS,
		OverchargeSantim:    overcharge,
	}
}

func CleanTraceDistance(trace []Point, maxKmh float64) int {
	if len(trace) < 2 {
		return 0
	}
	total := 0.0
	for i := 1; i < len(trace); i++ {
		a, b := trace[i-1], trace[i]
		d := HaversineM(a.Lat, a.Lng, b.Lat, b.Lng)
		dt := float64(b.T - a.T)
		if dt <= 0 {
			continue
		}
		kmh := (d / 1000.0) / (dt / 3600.0)
		if kmh > maxKmh {
			continue // drop impossible segment
		}
		total += d
	}
	return int(math.Round(total))
}

func MaxSpeedKmh(trace []Point) float64 {
	max := 0.0
	for i := 1; i < len(trace); i++ {
		a, b := trace[i-1], trace[i]
		dt := float64(b.T - a.T)
		if dt <= 0 {
			continue
		}
		d := HaversineM(a.Lat, a.Lng, b.Lat, b.Lng)
		kmh := (d / 1000.0) / (dt / 3600.0)
		if kmh > max {
			max = kmh
		}
	}
	return max
}

func HaversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	p1 := lat1 * math.Pi / 180
	p2 := lat2 * math.Pi / 180
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return R * c
}

func ParseTrace(raw json.RawMessage) ([]Point, error) {
	var pts []Point
	if len(raw) == 0 {
		return pts, nil
	}
	if err := json.Unmarshal(raw, &pts); err != nil {
		return nil, err
	}
	return pts, nil
}

func TraceJSON(pts []Point) (json.RawMessage, error) {
	return json.Marshal(pts)
}

// BuildLinearTrace creates a simple timed polyline between two points for tests/simulator fallback.
func BuildLinearTrace(lat1, lng1, lat2, lng2 float64, start time.Time, points int, durationS int) []Point {
	if points < 2 {
		points = 2
	}
	out := make([]Point, 0, points)
	for i := 0; i < points; i++ {
		f := float64(i) / float64(points-1)
		t := start.Add(time.Duration(float64(durationS)*f) * time.Second)
		out = append(out, Point{
			Lat: lat1 + (lat2-lat1)*f,
			Lng: lng1 + (lng2-lng1)*f,
			T:   t.Unix(),
		})
	}
	return out
}
