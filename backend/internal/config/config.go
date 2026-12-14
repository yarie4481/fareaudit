package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL      string
	HTTPAddr         string
	JWTSecret        string
	InternalJobSecret string
	GeminiAPIKey     string
	GeminiModel      string
	TelegramBotToken string
	TelegramOpsChat  string
	SMTPHost         string
	SMTPPort         int
	SMTPUser         string
	SMTPPass         string
	SMTPFrom         string
	OSRMBaseURL      string
	OpenMeteoBaseURL string
}

func Load() (*Config, error) {
	_ = godotenv.Load("../.env")
	_ = godotenv.Load(".env")

	port, _ := strconv.Atoi(getenv("SMTP_PORT", "587"))
	return &Config{
		DatabaseURL:       getenv("DATABASE_URL", "postgres://fareaudit:fareaudit@localhost:5435/fareaudit?sslmode=disable"),
		HTTPAddr:          getenv("HTTP_ADDR", ":8080"),
		JWTSecret:         getenv("JWT_SECRET", "dev-jwt-secret-change-me"),
		InternalJobSecret: getenv("INTERNAL_JOB_SECRET", "dev-internal-secret"),
		GeminiAPIKey:      os.Getenv("GEMINI_API_KEY"),
		GeminiModel:       getenv("GEMINI_MODEL", "gemini-3.5-flash-lite"),
		TelegramBotToken:  os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramOpsChat:   os.Getenv("TELEGRAM_OPS_CHAT_ID"),
		SMTPHost:          getenv("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:          port,
		SMTPUser:          os.Getenv("SMTP_USER"),
		SMTPPass:          os.Getenv("SMTP_PASS"),
		SMTPFrom:          getenv("SMTP_FROM", os.Getenv("SMTP_USER")),
		OSRMBaseURL:       getenv("OSRM_BASE_URL", "https://router.project-osrm.org"),
		OpenMeteoBaseURL:  getenv("OPEN_METEO_BASE_URL", "https://api.open-meteo.com"),
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
