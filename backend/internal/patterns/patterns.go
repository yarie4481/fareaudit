package patterns

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/yarie4481/fareaudit/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Finding struct {
	Kind        string
	SubjectType string
	SubjectID   *uint
	Summary     string
	Details     map[string]any
}

func Run(db *gorm.DB) ([]models.PatternFinding, error) {
	since := time.Now().UTC().Add(-30 * 24 * time.Hour)
	var out []models.PatternFinding

	// Drivers with many detour/gps cases.
	type row struct {
		DriverID uint
		Cnt      int64
	}
	var drivers []row
	db.Model(&models.Case{}).
		Select("driver_id as driver_id, count(*) as cnt").
		Where("created_at >= ? AND driver_id IS NOT NULL AND cause IN ?", since, []string{"detour", "gps_fault"}).
		Group("driver_id").Having("count(*) >= ?", 3).
		Scan(&drivers)
	for _, d := range drivers {
		id := d.DriverID
		f := models.PatternFinding{
			Kind:        "driver_repeat_fault",
			SubjectType: "driver",
			SubjectID:   &id,
			Summary:     fmt.Sprintf("Driver #%d has %d detour/GPS cases in 30 days", d.DriverID, d.Cnt),
		}
		raw, _ := json.Marshal(map[string]any{"count": d.Cnt, "window_days": 30})
		f.Details = datatypes.JSON(raw)
		if err := db.Create(&f).Error; err != nil {
			return nil, err
		}
		out = append(out, f)

		// Open a pattern review case.
		caseRow := models.Case{
			DriverID:         &id,
			Source:           models.CaseSourcePattern,
			Status:           models.CaseStatusPendingApproval,
			Cause:            "detour",
			Confidence:       0.9,
			Explanation:      f.Summary,
			PolicyRuleCode:   "P3",
			AutonomyRequired: models.AutonomySupervisor,
			Language:         "en",
		}
		reasons, _ := json.Marshal([]string{"pattern", "detour"})
		caseRow.FlagReasons = datatypes.JSON(reasons)
		_ = db.Create(&caseRow)
	}

	var passengers []row
	db.Model(&models.Case{}).
		Select("passenger_id as driver_id, count(*) as cnt").
		Where("created_at >= ? AND passenger_id IS NOT NULL AND status = ?", since, models.CaseStatusClosed).
		Group("passenger_id").Having("count(*) >= ?", 4).
		Scan(&passengers)
	for _, p := range passengers {
		id := p.DriverID
		f := models.PatternFinding{
			Kind:        "passenger_repeat_cases",
			SubjectType: "passenger",
			SubjectID:   &id,
			Summary:     fmt.Sprintf("Passenger #%d had %d closed cases in 30 days", id, p.Cnt),
		}
		raw, _ := json.Marshal(map[string]any{"count": p.Cnt})
		f.Details = datatypes.JSON(raw)
		if err := db.Create(&f).Error; err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}
