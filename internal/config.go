package internal

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds all application settings loaded from environment variables.
type Config struct {
	Port        string
	DatabaseURL string
	DBHost      string
	DBPort      string
	DBUser      string
	DBPassword  string
	DBName      string
	RedisURL    string
	RedisAddr   string
	RedisPass   string
	RedisDB     int
	WorkerCount int
	MaxRetries  int
}

// LoadConfig reads .env file (if present) and environment variables.
func LoadConfig() (*Config, error) {
	_ = godotenv.Load()

	return &Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: getEnv("DATABASE_URL", ""),
		DBHost:      getEnv("DB_HOST", "localhost"),
		DBPort:      getEnv("DB_PORT", "5432"),
		DBUser:      getEnv("DB_USER", "postgres"),
		DBPassword:  getEnv("DB_PASSWORD", "postgres"),
		DBName:      getEnv("DB_NAME", "taskqueue"),
		RedisURL:    getRedisURL(),
		RedisAddr:   getRedisAddr(),
		RedisPass:   getRedisPass(),
		RedisDB:     getEnvAsInt("REDIS_DB", 0),
		WorkerCount: getEnvAsInt("WORKER_COUNT", 3),
		MaxRetries:  getEnvAsInt("MAX_RETRIES", 3),
	}, nil
}

// getRedisURL checks for full Redis URL (Railway format).
func getRedisURL() string {
	for _, key := range []string{"REDIS_URL", "REDIS_PRIVATE_URL", "REDIS_PUBLIC_URL"} {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	return ""
}

// getRedisAddr checks multiple env var names for Railway compatibility.
func getRedisAddr() string {
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		return v
	}
	host := os.Getenv("REDISHOST")
	port := os.Getenv("REDISPORT")
	if host != "" && port != "" {
		return host + ":" + port
	}
	if host != "" {
		return host + ":6379"
	}
	return "localhost:6379"
}

// getRedisPass checks multiple env var names for Railway compatibility.
func getRedisPass() string {
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		return v
	}
	if v := os.Getenv("REDISPASSWORD"); v != "" {
		return v
	}
	return ""
}

// getEnv returns the environment value or a default.
func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

// getEnvAsInt parses an integer environment variable.
func getEnvAsInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return defaultVal
}
