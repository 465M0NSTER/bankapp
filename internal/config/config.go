package config

import (
	"os"
	"strconv"
)

// Config holds all environment-driven application configuration.
type Config struct {
	HTTPPort string

	DBHost   string
	DBPort   string
	DBUser   string
	DBPass   string
	DBName   string
	DBSchema string
	DBSSL    string

	JWTSecret  string
	HMACSecret string
	PGPKey     string // passphrase/key used for symmetric pgp_sym_encrypt in pgcrypto

	SMTPHost string
	SMTPPort int
	SMTPUser string
	SMTPPass string

	CBRMargin float64 // percentage points added to CBR key rate

	SchedulerIntervalHours int
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

// Load reads configuration from environment variables, applying sane defaults
// for local development. In production all secrets must be supplied via env.
func Load() *Config {
	return &Config{
		HTTPPort: getEnv("HTTP_PORT", "8080"),

		DBHost:   getEnv("DB_HOST", "localhost"),
		DBPort:   getEnv("DB_PORT", "5432"),
		DBUser:   getEnv("DB_USER", "postgres"),
		DBPass:   getEnv("DB_PASS", "password"),
		DBName:   getEnv("DB_NAME", "postgres"),
		DBSchema: getEnv("DB_SCHEMA", "bankapp"),
		DBSSL:    getEnv("DB_SSLMODE", "disable"),

		JWTSecret:  getEnv("JWT_SECRET", "change-me-in-production"),
		HMACSecret: getEnv("HMAC_SECRET", "change-me-hmac-secret"),
		PGPKey:     getEnv("PGP_KEY", "change-me-pgp-passphrase"),

		SMTPHost: getEnv("SMTP_HOST", "smtp.example.com"),
		SMTPPort: getEnvInt("SMTP_PORT", 587),
		SMTPUser: getEnv("SMTP_USER", "noreply@example.com"),
		SMTPPass: getEnv("SMTP_PASS", ""),

		CBRMargin: getEnvFloat("CBR_MARGIN", 5.0),

		SchedulerIntervalHours: getEnvInt("SCHEDULER_INTERVAL_HOURS", 12),
	}
}

// DSN builds the PostgreSQL connection string for lib/pq.
func (c *Config) DSN() string {
	return "host=" + c.DBHost +
		" port=" + c.DBPort +
		" user=" + c.DBUser +
		" password=" + c.DBPass +
		" dbname=" + c.DBName +
		" sslmode=" + c.DBSSL +
		" search_path=bankapp"
}
