package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yarie4481/fareaudit/internal/agent"
	"github.com/yarie4481/fareaudit/internal/config"
	"github.com/yarie4481/fareaudit/internal/db"
	"github.com/yarie4481/fareaudit/internal/digest"
	"github.com/yarie4481/fareaudit/internal/handlers"
	"github.com/yarie4481/fareaudit/internal/jobs"
	"github.com/yarie4481/fareaudit/internal/middleware"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/notify"
	"github.com/yarie4481/fareaudit/internal/osrm"
	"github.com/yarie4481/fareaudit/internal/patterns"
	"github.com/yarie4481/fareaudit/internal/seed"
	"github.com/yarie4481/fareaudit/internal/telegram"
	"github.com/yarie4481/fareaudit/internal/weather"
	"gorm.io/gorm"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	gdb, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	if err := gdb.AutoMigrate(models.AllModels()...); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if err := seed.Run(gdb); err != nil {
		log.Fatalf("seed: %v", err)
	}

	api := &handlers.API{DB: gdb}
	email := &notify.EmailSender{Cfg: cfg, DB: gdb}
	tg := telegram.New(cfg.TelegramBotToken, gdb)
	approval := &handlers.ApprovalAPI{API: *api, Email: email, TG: tg}

	engine := &agent.Engine{
		DB:     gdb,
		Gemini: agent.NewGemini(cfg.GeminiAPIKey, cfg.GeminiModel),
		Tools: &agent.ToolRuntime{
			DB:      gdb,
			OSRM:    osrm.New(cfg.OSRMBaseURL),
			Weather: weather.New(cfg.OpenMeteoBaseURL),
		},
	}

	worker := jobs.New(gdb)
	worker.Register("investigate_case", func(db *gorm.DB, job models.Job) error {
		var payload struct {
			CaseID uint `json:"case_id"`
		}
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return err
		}
		return engine.Investigate(payload.CaseID)
	})
	worker.Register("daily_digest", func(db *gorm.DB, job models.Job) error {
		return digest.Send(db, email, tg, cfg.TelegramOpsChat, cfg.SMTPFrom)
	})
	worker.Register("patterns", func(db *gorm.DB, job models.Job) error {
		_, err := patterns.Run(db)
		return err
	})
	worker.Start(2 * time.Second)

	tg.OnCase = func(caseID uint) {
		_ = worker.Enqueue("investigate_case", map[string]any{"case_id": caseID})
	}
	tg.StartPolling()

	ops := &handlers.OpsAPI{
		API:     *api,
		Engine:  engine,
		Email:   email,
		TG:      tg,
		OpsChat: cfg.TelegramOpsChat,
		MailTo:  cfg.SMTPFrom,
	}

	// Schedule digest + patterns once a day from process start + 24h ticks.
	go func() {
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for range t.C {
			_ = worker.Enqueue("daily_digest", map[string]any{})
			_ = worker.Enqueue("patterns", map[string]any{})
		}
	}()

	r := gin.Default()
	r.Use(cors())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"ok":              true,
			"service":         "fareaudit",
			"gemini":          engine.Gemini.Enabled(),
			"gemini_model":    cfg.GeminiModel,
			"smtp_configured": cfg.SMTPUser != "" && cfg.SMTPPass != "",
			"telegram":        tg.Enabled(),
		})
	})

	log.Printf("integrations gemini=%v model=%s smtp=%v telegram=%v", engine.Gemini.Enabled(), cfg.GeminiModel, cfg.SMTPPass != "", tg.Enabled())

	r.POST("/api/auth/login", func(c *gin.Context) {
		c.Set("jwt_secret", cfg.JWTSecret)
		api.Login(c)
	})

	authz := r.Group("/api")
	authz.Use(middleware.JWT(cfg.JWTSecret))
	{
		authz.GET("/me", api.Me)
		authz.GET("/stats", api.Stats)
		authz.GET("/trips", api.ListTrips)
		authz.POST("/trips", api.PostTrip)
		authz.POST("/trips/:id/process", api.ProcessTrip)
		authz.GET("/cases", api.ListCases)
		authz.GET("/cases/:id", api.GetCase)
		authz.POST("/cases/:id/approve", approval.ApproveCase)
		authz.POST("/cases/:id/reject", approval.RejectCase)
		authz.POST("/simulator/generate", api.Simulate)
		authz.GET("/policy", api.ListPolicy)
		authz.GET("/jobs/failed", api.ListFailedJobs)
		authz.GET("/patterns", ops.ListPatterns)
		authz.POST("/patterns/run", ops.RunPatterns)
		authz.POST("/digest/run", ops.RunDigest)
		authz.GET("/eval/runs", ops.ListEval)
		authz.POST("/eval/runs", ops.RunEval)
	}

	internal := r.Group("/internal")
	internal.Use(middleware.InternalSecret(cfg.InternalJobSecret))
	{
		internal.POST("/trips", api.PostTrip)
		internal.POST("/simulator/generate", api.Simulate)
		internal.POST("/jobs/investigate", func(c *gin.Context) {
			var body struct {
				CaseID uint `json:"case_id"`
			}
			if err := c.ShouldBindJSON(&body); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			if err := engine.Investigate(body.CaseID); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})
		internal.POST("/jobs/daily-digest", ops.RunDigest)
		internal.POST("/jobs/patterns", ops.RunPatterns)
	}

	log.Printf("FareAudit API listening on %s", cfg.HTTPAddr)
	if err := r.Run(cfg.HTTPAddr); err != nil {
		log.Fatal(err)
	}
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Internal-Secret")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
