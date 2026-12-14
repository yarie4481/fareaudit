package simulator

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/yarie4481/fareaudit/internal/checks"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/tariff"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Synthetic Addis Ababa corridors. No real customer data.
var corridors = []struct {
	Name string
	ALat, ALng, BLat, BLng float64
	DistanceM, DurationS int
}{
	{"Bole-Piassa", 8.9950, 38.7993, 9.0340, 38.7525, 10300, 700},
	{"CMC-Mexico", 9.0220, 38.8250, 9.0100, 38.7450, 9800, 650},
	{"Kazanchis-Saris", 9.0180, 38.7630, 8.9700, 38.7900, 8600, 600},
	{"Megenagna-Lideta", 9.0205, 38.8010, 9.0050, 38.7400, 9200, 620},
}

type Fault string

const (
	FaultNone     Fault = "none"
	FaultGPSJump  Fault = "gps_jump"
	FaultDetour   Fault = "detour"
	FaultWrongFare Fault = "wrong_fare"
	FaultLongTrip Fault = "long_trip"
	FaultLostGPS  Fault = "lost_gps"
)

type GenerateRequest struct {
	Count int    `json:"count"`
	Fault string `json:"fault"` // empty = mix
}

type GenerateResult struct {
	Created int      `json:"created"`
	TripIDs []uint   `json:"trip_ids"`
	Faults  []string `json:"faults"`
}

func Generate(db *gorm.DB, req GenerateRequest) (*GenerateResult, error) {
	if req.Count <= 0 {
		req.Count = 5
	}
	if req.Count > 50 {
		req.Count = 50
	}

	drivers, passengers, err := ensurePeople(db)
	if err != nil {
		return nil, err
	}

	out := &GenerateResult{}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	for i := 0; i < req.Count; i++ {
		fault := Fault(req.Fault)
		if fault == "" {
			fault = pickFault(rng)
		}
		c := corridors[rng.Intn(len(corridors))]
		driver := drivers[rng.Intn(len(drivers))]
		passenger := passengers[rng.Intn(len(passengers))]

		trip, err := buildTrip(rng, c.ALat, c.ALng, c.BLat, c.BLng, c.DistanceM, c.DurationS, driver.ID, passenger.ID, fault)
		if err != nil {
			return nil, err
		}
		if err := db.Create(trip).Error; err != nil {
			return nil, err
		}
		out.Created++
		out.TripIDs = append(out.TripIDs, trip.ID)
		out.Faults = append(out.Faults, string(fault))
	}
	return out, nil
}

func pickFault(rng *rand.Rand) Fault {
	opts := []Fault{FaultNone, FaultNone, FaultGPSJump, FaultDetour, FaultWrongFare, FaultLongTrip, FaultLostGPS}
	return opts[rng.Intn(len(opts))]
}

func buildTrip(rng *rand.Rand, aLat, aLng, bLat, bLng float64, distM, durS int, driverID, passengerID uint, fault Fault) (*models.Trip, error) {
	start := time.Now().UTC().Add(-time.Duration(rng.Intn(48)) * time.Hour)
	trace := checks.BuildLinearTrace(aLat, aLng, bLat, bLng, start, 40, durS)
	recordedDist := distM
	recordedDur := durS
	label := string(fault)

	switch fault {
	case FaultGPSJump:
		mid := len(trace) / 2
		trace[mid].Lat += 0.08
		trace[mid].Lng += 0.06
		recordedDist = distM + 12000
	case FaultDetour:
		// Push midpoint sideways to lengthen the path.
		mid := len(trace) / 2
		trace[mid].Lat += 0.02
		trace[mid].Lng -= 0.015
		// Rebuild distances roughly.
		recordedDist = int(float64(distM) * 1.45)
		recordedDur = int(float64(durS) * 1.35)
		trace = checks.BuildLinearTrace(aLat, aLng, bLat, bLng, start, 40, recordedDur)
		trace[mid].Lat += 0.02
		trace[mid].Lng -= 0.015
	case FaultWrongFare:
		// Distance OK but fare wrong — handled below.
	case FaultLongTrip:
		recordedDur = durS * 3
		end := start.Add(time.Duration(recordedDur) * time.Second)
		trace[len(trace)-1].T = end.Unix()
		// stretch timestamps
		for i := range trace {
			f := float64(i) / float64(len(trace)-1)
			trace[i].T = start.Add(time.Duration(float64(recordedDur)*f) * time.Second).Unix()
		}
	case FaultLostGPS:
		// Drop middle points and leave a sparse jump-ish gap.
		if len(trace) > 10 {
			trace = append(trace[:4], trace[len(trace)-4:]...)
		}
		recordedDist = distM + 5000
	case FaultNone:
		label = "none"
	}

	base := tariff.DefaultBaseSantim
	perKm := tariff.DefaultPerKmSantim
	perMin := tariff.DefaultPerMinSantim
	fair := tariff.FareFromDistance(recordedDist, recordedDur, base, perKm, perMin)
	charged := fair
	if fault == FaultWrongFare {
		charged = int64(math.Round(float64(fair) * 1.20)) // 20% overcharge
	}
	if fault == FaultDetour || fault == FaultGPSJump {
		charged = tariff.FareFromDistance(recordedDist, recordedDur, base, perKm, perMin)
	}

	raw, err := json.Marshal(trace)
	if err != nil {
		return nil, err
	}

	return &models.Trip{
		ExternalID:        fmt.Sprintf("SIM-%d-%d", time.Now().UnixNano(), rng.Intn(10000)),
		DriverID:          driverID,
		PassengerID:       passengerID,
		PickupLat:         aLat,
		PickupLng:         aLng,
		DropoffLat:        bLat,
		DropoffLng:        bLng,
		StartedAt:         start,
		EndedAt:           start.Add(time.Duration(recordedDur) * time.Second),
		RecordedDistanceM: recordedDist,
		RecordedDurationS: recordedDur,
		ChargedFareSantim: charged,
		BaseFareSantim:    base,
		PerKmSantim:       perKm,
		PerMinSantim:      perMin,
		GPSTrace:          datatypes.JSON(raw),
		Status:            models.TripStatusReceived,
		HiddenFaultLabel:  label,
		ExpectedDistanceM: distM,
		ExpectedDurationS: durS,
	}, nil
}

func ensurePeople(db *gorm.DB) ([]models.Driver, []models.Passenger, error) {
	var drivers []models.Driver
	var passengers []models.Passenger
	if err := db.Find(&drivers).Error; err != nil {
		return nil, nil, err
	}
	if err := db.Find(&passengers).Error; err != nil {
		return nil, nil, err
	}
	if len(drivers) == 0 || len(passengers) == 0 {
		return nil, nil, fmt.Errorf("seed drivers and passengers first")
	}
	return drivers, passengers, nil
}
