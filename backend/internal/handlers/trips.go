package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/simulator"
	"github.com/yarie4481/fareaudit/internal/tripaudit"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type API struct {
	DB *gorm.DB
}

type tripIn struct {
	ExternalID        string          `json:"external_id" binding:"required"`
	DriverID          uint            `json:"driver_id" binding:"required"`
	PassengerID       uint            `json:"passenger_id" binding:"required"`
	PickupLat         float64         `json:"pickup_lat"`
	PickupLng         float64         `json:"pickup_lng"`
	DropoffLat        float64         `json:"dropoff_lat"`
	DropoffLng        float64         `json:"dropoff_lng"`
	StartedAt         time.Time       `json:"started_at"`
	EndedAt           time.Time       `json:"ended_at"`
	RecordedDistanceM int             `json:"recorded_distance_m"`
	RecordedDurationS int             `json:"recorded_duration_s"`
	ChargedFareSantim int64           `json:"charged_fare_santim"`
	BaseFareSantim    int64           `json:"base_fare_santim"`
	PerKmSantim       int64           `json:"per_km_santim"`
	PerMinSantim      int64           `json:"per_min_santim"`
	ExpectedDistanceM int             `json:"expected_distance_m"`
	ExpectedDurationS int             `json:"expected_duration_s"`
	GPSTrace          json.RawMessage `json:"gps_trace"`
	Rained            bool            `json:"rained"`
}

func (a *API) PostTrip(c *gin.Context) {
	var in tripIn
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	trip := models.Trip{
		ExternalID:        in.ExternalID,
		DriverID:          in.DriverID,
		PassengerID:       in.PassengerID,
		PickupLat:         in.PickupLat,
		PickupLng:         in.PickupLng,
		DropoffLat:        in.DropoffLat,
		DropoffLng:        in.DropoffLng,
		StartedAt:         in.StartedAt,
		EndedAt:           in.EndedAt,
		RecordedDistanceM: in.RecordedDistanceM,
		RecordedDurationS: in.RecordedDurationS,
		ChargedFareSantim: in.ChargedFareSantim,
		BaseFareSantim:    in.BaseFareSantim,
		PerKmSantim:       in.PerKmSantim,
		PerMinSantim:      in.PerMinSantim,
		ExpectedDistanceM: in.ExpectedDistanceM,
		ExpectedDurationS: in.ExpectedDurationS,
		GPSTrace:          datatypes.JSON(in.GPSTrace),
		Status:            models.TripStatusReceived,
	}

	if err := a.DB.Create(&trip).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	caseRow, err := a.processTrip(trip.ID, in.Rained)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	a.DB.Preload("Driver").Preload("Passenger").First(&trip, trip.ID)
	c.JSON(http.StatusCreated, gin.H{"trip": trip, "case": caseRow})
}

func (a *API) ProcessTrip(c *gin.Context) {
	id := c.Param("id")
	var trip models.Trip
	if err := a.DB.First(&trip, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "trip not found"})
		return
	}
	caseRow, err := a.processTrip(trip.ID, false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	a.DB.First(&trip, trip.ID)
	c.JSON(http.StatusOK, gin.H{"trip": trip, "case": caseRow})
}

func (a *API) processTrip(tripID uint, rained bool) (*models.Case, error) {
	trip, rep, err := tripaudit.EnrichTrip(a.DB, tripID, rained)
	if err != nil {
		return nil, err
	}
	if !rep.Flagged {
		return nil, nil
	}

	// Avoid duplicate trip-check cases for the same trip.
	var existing models.Case
	if err := a.DB.Where("trip_id = ? AND source = ?", trip.ID, models.CaseSourceTripCheck).First(&existing).Error; err == nil {
		return &existing, nil
	}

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
	if err := a.DB.Create(&caseRow).Error; err != nil {
		return nil, err
	}

	payload, _ := json.Marshal(map[string]any{"case_id": caseRow.ID})
	job := models.Job{
		Type:        "investigate_case",
		Payload:     datatypes.JSON(payload),
		Status:      models.JobPending,
		MaxAttempts: 5,
		RunAfter:    time.Now().UTC(),
	}
	_ = a.DB.Create(&job).Error

	return &caseRow, nil
}

func (a *API) Simulate(c *gin.Context) {
	var req simulator.GenerateRequest
	_ = c.ShouldBindJSON(&req)
	res, err := simulator.Generate(a.DB, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var cases []models.Case
	for _, id := range res.TripIDs {
		caseRow, err := a.processTrip(id, false)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if caseRow != nil {
			cases = append(cases, *caseRow)
		}
	}
	c.JSON(http.StatusOK, gin.H{"generated": res, "cases_opened": len(cases), "cases": cases})
}

func (a *API) ListTrips(c *gin.Context) {
	var trips []models.Trip
	q := a.DB.Preload("Driver").Preload("Passenger").Order("id desc").Limit(100)
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Find(&trips).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"trips": trips})
}

func (a *API) ListCases(c *gin.Context) {
	var cases []models.Case
	q := a.DB.Preload("Trip").Preload("Driver").Preload("Passenger").Order("id desc").Limit(100)
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Find(&cases).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"cases": cases})
}

func (a *API) GetCase(c *gin.Context) {
	var caseRow models.Case
	if err := a.DB.Preload("Trip").Preload("Driver").Preload("Passenger").First(&caseRow, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "case not found"})
		return
	}
	var actions []models.ProposedAction
	_ = a.DB.Where("case_id = ?", caseRow.ID).Find(&actions).Error
	var steps []models.AgentStep
	_ = a.DB.Where("case_id = ?", caseRow.ID).Order("step_index asc").Find(&steps).Error
	var messages []models.CaseMessage
	_ = a.DB.Where("case_id = ?", caseRow.ID).Order("id asc").Find(&messages).Error
	c.JSON(http.StatusOK, gin.H{"case": caseRow, "actions": actions, "steps": steps, "messages": messages})
}

func (a *API) Stats(c *gin.Context) {
	var trips, flagged, casesOpen int64
	var overcharge int64
	a.DB.Model(&models.Trip{}).Count(&trips)
	a.DB.Model(&models.Trip{}).Where("status = ?", models.TripStatusFlagged).Count(&flagged)
	a.DB.Model(&models.Case{}).Where("status NOT IN ?", []string{string(models.CaseStatusClosed), string(models.CaseStatusRejected)}).Count(&casesOpen)
	a.DB.Model(&models.Case{}).Select("COALESCE(SUM(overcharge_santim),0)").Scan(&overcharge)
	c.JSON(http.StatusOK, gin.H{
		"trips_checked":     trips,
		"trips_flagged":     flagged,
		"cases_open":        casesOpen,
		"overcharge_santim": overcharge,
	})
}
