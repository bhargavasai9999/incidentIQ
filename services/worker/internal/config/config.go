package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds runtime settings for the IncidentIQ background worker.
type Config struct {
	Port                      int
	LogLevel                  string
	DatabaseURL               string
	RedisURL                  string
	APIURL                    string
	JaegerURL                 string
	PrometheusURL             string
	AIEngineURL               string
	ServiceDiscoveryInterval  time.Duration
	TopologyUpdateInterval    time.Duration
	BaselineComputeInterval   time.Duration
	IncidentDetectionInterval time.Duration
	ErrorRateThreshold        float64
	LatencyMultiplier         float64
	ResourceThreshold         float64
}

// Load parses worker configuration from environment variables.
func Load() *Config {
	return &Config{
		Port:                      getEnvInt("PORT", 8081),
		LogLevel:                  getEnv("LOG_LEVEL", "info"),
		DatabaseURL:               getEnv("DATABASE_URL", "postgres://incidentiq:incidentiq_secret@localhost:5432/incidentiq?sslmode=disable"),
		RedisURL:                  getEnv("REDIS_URL", "redis://localhost:6379"),
		APIURL:                    getEnv("API_URL", "http://localhost:8080"),
		JaegerURL:                 getEnv("JAEGER_URL", "http://localhost:16686"),
		PrometheusURL:             getEnv("PROMETHEUS_URL", "http://localhost:9090"),
		AIEngineURL:               getEnv("AI_ENGINE_URL", "http://localhost:8000"),
		ServiceDiscoveryInterval:  getEnvDuration("SERVICE_DISCOVERY_INTERVAL", 30*time.Second),
		TopologyUpdateInterval:    getEnvDuration("TOPOLOGY_UPDATE_INTERVAL", 60*time.Second),
		BaselineComputeInterval:   getEnvDuration("BASELINE_COMPUTE_INTERVAL", 5*time.Minute),
		IncidentDetectionInterval: getEnvDuration("INCIDENT_DETECTION_INTERVAL", 15*time.Second),
		ErrorRateThreshold:        getEnvFloat("ERROR_RATE_THRESHOLD", 0.05),
		LatencyMultiplier:         getEnvFloat("LATENCY_ANOMALY_MULTIPLIER", 3.0),
		ResourceThreshold:         getEnvFloat("RESOURCE_SATURATION_THRESHOLD", 0.90),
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
		if n, err := strconv.Atoi(v); err == nil {
			return n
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

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
