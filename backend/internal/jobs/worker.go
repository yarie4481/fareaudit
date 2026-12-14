package jobs

import (
	"encoding/json"
	"log"
	"time"

	"github.com/yarie4481/fareaudit/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Handler func(db *gorm.DB, job models.Job) error

type Worker struct {
	DB       *gorm.DB
	Handlers map[string]Handler
	stop     chan struct{}
}

func New(db *gorm.DB) *Worker {
	return &Worker{
		DB:       db,
		Handlers: map[string]Handler{},
		stop:     make(chan struct{}),
	}
}

func (w *Worker) Register(jobType string, h Handler) {
	w.Handlers[jobType] = h
}

func (w *Worker) Enqueue(jobType string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	job := models.Job{
		Type:        jobType,
		Payload:     raw,
		Status:      models.JobPending,
		MaxAttempts: 5,
		RunAfter:    time.Now().UTC(),
	}
	return w.DB.Create(&job).Error
}

func (w *Worker) Start(interval time.Duration) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-t.C:
				w.tick()
			}
		}
	}()
}

func (w *Worker) Stop() {
	close(w.stop)
}

func (w *Worker) tick() {
	for i := 0; i < 5; i++ {
		job, ok := w.claim()
		if !ok {
			return
		}
		h, exists := w.Handlers[job.Type]
		if !exists {
			w.fail(job, "unknown job type")
			continue
		}
		if err := h(w.DB, job); err != nil {
			w.retryOrFail(job, err.Error())
			continue
		}
		w.DB.Model(&job).Updates(map[string]any{
			"status":     models.JobDone,
			"last_error": "",
			"updated_at": time.Now().UTC(),
		})
	}
}

func (w *Worker) claim() (models.Job, bool) {
	var job models.Job
	err := w.DB.Transaction(func(tx *gorm.DB) error {
		q := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ? AND run_after <= ?", models.JobPending, time.Now().UTC()).
			Order("id asc").
			Limit(1).
			Find(&job)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		job.Status = models.JobRunning
		job.Attempts++
		job.UpdatedAt = time.Now().UTC()
		return tx.Save(&job).Error
	})
	if err != nil {
		return models.Job{}, false
	}
	return job, true
}

func (w *Worker) retryOrFail(job models.Job, msg string) {
	if job.Attempts >= job.MaxAttempts {
		w.fail(job, msg)
		return
	}
	delay := time.Duration(job.Attempts*job.Attempts) * 15 * time.Second
	w.DB.Model(&job).Updates(map[string]any{
		"status":     models.JobPending,
		"last_error": msg,
		"run_after":  time.Now().UTC().Add(delay),
		"updated_at": time.Now().UTC(),
	})
	log.Printf("job %d retry: %s", job.ID, msg)
}

func (w *Worker) fail(job models.Job, msg string) {
	w.DB.Model(&job).Updates(map[string]any{
		"status":     models.JobFailed,
		"last_error": msg,
		"updated_at": time.Now().UTC(),
	})
	log.Printf("job %d failed: %s", job.ID, msg)
}
