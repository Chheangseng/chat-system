package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port        string
	GinMode     string
	DatabaseURL string
}

func Load() *Config {
	port := getEnv("PORT", "8080")
	ginMode := getEnv("GIN_MODE", "debug")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		host := getEnv("DB_HOST", "localhost")
		dbPort := getEnv("DB_PORT", "5432")
		user := getEnv("DB_USER", "postgres")
		password := getEnv("DB_PASSWORD", "postgres")
		name := getEnv("DB_NAME", "chat_system")
		sslMode := getEnv("DB_SSLMODE", "disable")
		dbURL = fmt.Sprintf(
			"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
			host, dbPort, user, password, name, sslMode,
		)
	}

	return &Config{
		Port:        port,
		GinMode:     ginMode,
		DatabaseURL: dbURL,
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
