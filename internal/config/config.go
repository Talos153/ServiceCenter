package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	AppPort       string
	DBPath        string
	SessionSecret string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	sessionSecret := getEnv("SESSION_SECRET", "")
	if sessionSecret == "" || sessionSecret == "change-me-in-production" {
		return nil, fmt.Errorf("SESSION_SECRET must be set to a secure value in .env file")
	}

	cfg := &Config{
		AppPort:       getEnv("APP_PORT", "8080"),
		DBPath:        getEnv("DB_PATH", "service_center.db"),
		SessionSecret: sessionSecret,
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}