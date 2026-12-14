package telegram

import (
	"os"
	"testing"
	"time"

	"github.com/yarie4481/fareaudit/internal/db"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/seed"
	"github.com/yarie4481/fareaudit/internal/simulator"
)

func TestComplaintCreatesCase(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://fareaudit:fareaudit@localhost:5435/fareaudit?sslmode=disable"
	}
	gdb, err := db.Connect(dsn)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if err := gdb.AutoMigrate(models.AllModels()...); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := seed.Run(gdb); err != nil {
		t.Fatalf("seed: %v", err)
	}

	gen, err := simulator.Generate(gdb, simulator.GenerateRequest{Count: 1, Fault: "wrong_fare"})
	if err != nil {
		t.Fatalf("simulate: %v", err)
	}
	var trip models.Trip
	if err := gdb.First(&trip, gen.TripIDs[0]).Error; err != nil {
		t.Fatalf("trip: %v", err)
	}

	bot := New("test-token-not-used-for-send-path", gdb)
	chatID := "999001"
	text := "My fare was too high on trip " + trip.ExternalID
	if err := bot.handleMessage(chatID, text); err != nil {
		t.Fatalf("handle: %v", err)
	}

	var caseRow models.Case
	if err := gdb.Where("source = ? AND trip_id = ?", models.CaseSourceComplaint, trip.ID).
		Order("id desc").First(&caseRow).Error; err != nil {
		t.Fatalf("case not created: %v", err)
	}
	if caseRow.Status != models.CaseStatusOpen {
		t.Fatalf("status=%s", caseRow.Status)
	}
	var msg models.CaseMessage
	if err := gdb.Where("case_id = ?", caseRow.ID).First(&msg).Error; err != nil {
		t.Fatalf("message missing: %v", err)
	}
	var job models.Job
	if err := gdb.Where("type = ? AND status = ?", "investigate_case", models.JobPending).
		Order("id desc").First(&job).Error; err != nil {
		t.Fatalf("job missing: %v", err)
	}
	t.Logf("PASS case=#%d trip=%s job=#%d at %s", caseRow.ID, trip.ExternalID, job.ID, time.Now().UTC().Format(time.RFC3339))
}
