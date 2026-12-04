package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration for the IncidentIQ API service.
type Config struct {
	Port           int
	Environment    string
	LogLevel       string
	DatabaseURL    string
	RedisURL       string
	QdrantURL      string
	JaegerURL      string
	JaegerEndpoint string
	PrometheusURL  string
	AIEngineURL    string
	WorkerCount    int
	RequestTimeout time.Duration
	DBConnTimeout  time.Duration
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	return &Config{
		Port:           getEnvInt("PORT", 8080),
		Environment:    getEnv("ENVIRONMENT", "development"),
		LogLevel:       getEnv("LOG_LEVEL", "info"),
		DatabaseURL:    getEnv("DATABASE_URL", "postgres://incidentiq:incidentiq_secret@localhost:5432/incidentiq?sslmode=disable"),
		RedisURL:       getEnv("REDIS_URL", "redis://localhost:6379"),
		QdrantURL:      getEnv("QDRANT_URL", "http://localhost:6333"),
		JaegerURL:      getEnv("JAEGER_URL", "http://localhost:16686"),
		JaegerEndpoint: getEnv("JAEGER_ENDPOINT", "localhost:4317"),
		PrometheusURL:  getEnv("PROMETHEUS_URL", "http://localhost:9090"),
		AIEngineURL:    getEnv("AI_ENGINE_URL", "http://localhost:8000"),
		WorkerCount:    getEnvInt("WORKER_COUNT", 5),
		RequestTimeout: getEnvDuration("REQUEST_TIMEOUT", 30*time.Second),
		DBConnTimeout:  getEnvDuration("DB_CONN_TIMEOUT", 10*time.Second),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return fallback
}
