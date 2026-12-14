package eval

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/yarie4481/fareaudit/internal/agent"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/simulator"
	"github.com/yarie4481/fareaudit/internal/tripaudit"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Summary struct {
	Scenarios   int     `json:"scenarios"`
	Detected    int     `json:"detected"`
	CauseOK     int     `json:"cause_ok"`
	AvgSteps    float64 `json:"avg_steps"`
	DetectionPct float64 `json:"detection_pct"`
	CausePct    float64 `json:"cause_pct"`
}

var scenarios = []struct {
	Fault         string
	ExpectedCause string
}{
	{"gps_jump", "gps_fault"},
	{"detour", "detour"},
	{"wrong_fare", "fare_mismatch"},
	{"long_trip", "rain_delay"},
	{"none", "none"},
}

func Run(db *gorm.DB, engine *agent.Engine) (*models.EvalRun, error) {
	run := models.EvalRun{Label: "sim-" + time.Now().UTC().Format("20060102-150405")}
	if err := db.Create(&run).Error; err != nil {
		return nil, err
	}

	sum := Summary{}
	stepsTotal := 0
	for _, sc := range scenarios {
		sum.Scenarios++
		gen, err := simulator.Generate(db, simulator.GenerateRequest{Count: 1, Fault: sc.Fault})
		if err != nil {
			return nil, err
		}
		tripID := gen.TripIDs[0]
		trip, rep, err := tripaudit.EnrichTrip(db, tripID, sc.Fault == "long_trip")
		if err != nil {
			return nil, err
		}

		detected := rep.Flagged
		if sc.Fault == "none" {
			detected = !rep.Flagged
		}
		if detected {
			sum.Detected++
		}

		actualCause := ""
		steps := 0
		correct := false
		conf := 0.0
		amountErr := int64(0)

		if sc.Fault != "none" && rep.Flagged {
			rawReasons, _ := json.Marshal(rep.Reasons)
			caseRow := models.Case{
				TripID:           &trip.ID,
				DriverID:         &trip.DriverID,
				PassengerID:      &trip.PassengerID,
				Source:           models.CaseSourceTripCheck,
				Status:           models.CaseStatusOpen,
				FlagReasons:      datatypes.JSON(rawReasons),
				OverchargeSantim: rep.OverchargeSantim,
				AutonomyRequired: models.AutonomyOperator,
				Language:         "en",
			}
			if err := db.Create(&caseRow).Error; err != nil {
				return nil, err
			}
			if err := engine.Investigate(caseRow.ID); err != nil {
				return nil, err
			}
			_ = db.First(&caseRow, caseRow.ID)
			actualCause = caseRow.Cause
			conf = caseRow.Confidence
			correct = actualCause == sc.ExpectedCause
			if correct {
				sum.CauseOK++
			}
			var runRow models.AgentRun
			if err := db.Where("case_id = ?", caseRow.ID).Order("id desc").First(&runRow).Error; err == nil {
				steps = runRow.StepsUsed
				stepsTotal += steps
			}
			if caseRow.OverchargeSantim > 0 {
				amountErr = 0
			}
		} else if sc.Fault == "none" {
			correct = !rep.Flagged
			if correct {
				sum.CauseOK++
			}
			actualCause = "none"
		}

		_ = db.Create(&models.EvalResult{
			RunID:             run.ID,
			Scenario:          sc.Fault,
			ExpectedCause:     sc.ExpectedCause,
			ActualCause:       actualCause,
			Detected:          detected,
			AmountErrorSantim: amountErr,
			Confidence:        conf,
			Steps:             steps,
			Correct:           correct,
		}).Error
	}

	if sum.Scenarios > 0 {
		sum.DetectionPct = float64(sum.Detected) / float64(sum.Scenarios) * 100
		sum.CausePct = float64(sum.CauseOK) / float64(sum.Scenarios) * 100
		sum.AvgSteps = float64(stepsTotal) / float64(sum.Scenarios)
	}
	raw, _ := json.Marshal(sum)
	run.Summary = datatypes.JSON(raw)
	db.Save(&run)
	return &run, nil
}

func FormatSummary(run models.EvalRun) string {
	var s Summary
	_ = json.Unmarshal(run.Summary, &s)
	return fmt.Sprintf("Eval %s: detection %.0f%% cause %.0f%% avg steps %.1f (%d scenarios)",
		run.Label, s.DetectionPct, s.CausePct, s.AvgSteps, s.Scenarios)
}
