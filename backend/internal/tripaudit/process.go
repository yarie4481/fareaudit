package tripaudit

import (
	"encoding/json"

	"github.com/yarie4481/fareaudit/internal/checks"
	"github.com/yarie4481/fareaudit/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EnrichTrip runs the four checks, stores results on the trip, and returns the report.
func EnrichTrip(db *gorm.DB, tripID uint, rained bool) (models.Trip, checks.Report, error) {
	var trip models.Trip
	if err := db.First(&trip, tripID).Error; err != nil {
		return trip, checks.Report{}, err
	}
	trace, err := checks.ParseTrace(json.RawMessage(trip.GPSTrace))
	if err != nil {
		return trip, checks.Report{}, err
	}

	expectedDist := trip.ExpectedDistanceM
	expectedDur := trip.ExpectedDurationS
	if expectedDist == 0 {
		expectedDist = trip.RecordedDistanceM
	}
	if expectedDur == 0 {
		expectedDur = trip.RecordedDurationS
	}

	rep := checks.Run(checks.Input{
		Trace:             trace,
		RecordedDistanceM: trip.RecordedDistanceM,
		RecordedDurationS: trip.RecordedDurationS,
		ChargedFareSantim: trip.ChargedFareSantim,
		ExpectedDistanceM: expectedDist,
		ExpectedDurationS: expectedDur,
		BaseFareSantim:    trip.BaseFareSantim,
		PerKmSantim:       trip.PerKmSantim,
		PerMinSantim:      trip.PerMinSantim,
		Rained:            rained,
		Thresholds:        checks.DefaultThresholds(),
	})

	rawResults, _ := json.Marshal(rep)
	trip.CheckResults = datatypes.JSON(rawResults)
	trip.CleanedDistanceM = rep.CleanedDistanceM
	trip.CorrectedFareSantim = rep.CorrectedFareSantim
	trip.ExpectedDistanceM = expectedDist
	trip.ExpectedDurationS = expectedDur
	if rep.Flagged {
		trip.Status = models.TripStatusFlagged
	} else if trip.Status == models.TripStatusReceived {
		trip.Status = models.TripStatusClean
	}
	if err := db.Save(&trip).Error; err != nil {
		return trip, rep, err
	}
	return trip, rep, nil
}

func MergeReasons(extra string, checkReasons []string) []string {
	out := []string{}
	if extra != "" {
		out = append(out, extra)
	}
	seen := map[string]bool{}
	if extra != "" {
		seen[extra] = true
	}
	for _, r := range checkReasons {
		if !seen[r] {
			out = append(out, r)
			seen[r] = true
		}
	}
	return out
}
