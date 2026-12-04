package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config contains the environment-backed settings needed by the API process.
type Config struct {
	DatabaseURL string
	DBHost      string
	DBPort      int
	DBUser      string
	DBPassword  string
	DBName      string
	DBSSLMode   string
	ServerAddr  string
	CORSOrigins []string
}

// Load reads settings from the environment, using local-development defaults.
func Load() (Config, error) {
	dbPort := 5432
	if value := strings.TrimSpace(os.Getenv("DB_PORT")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("DB_PORT must be a valid TCP port")
		}
		dbPort = parsed
	}

	origins := strings.Split(envOr("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"), ",")
	cleanOrigins := make([]string, 0, len(origins))
	for _, origin := range origins {
		if origin = strings.TrimSpace(origin); origin != "" {
			cleanOrigins = append(cleanOrigins, origin)
		}
	}

	return Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DBHost:      envOr("DB_HOST", "localhost"),
		DBPort:      dbPort,
		DBUser:      envOr("DB_USER", "eneba_user"),
		DBPassword:  envOr("DB_PASSWORD", "eneba_pass"),
		DBName:      envOr("DB_NAME", "eneba_db"),
		DBSSLMode:   envOr("DB_SSLMODE", "disable"),
		ServerAddr:  envOr("SERVER_ADDR", ":8080"),
		CORSOrigins: cleanOrigins,
	}, nil
}

// PostgreSQLURL returns DATABASE_URL when set, otherwise builds a URL from DB_*.
func (c Config) PostgreSQLURL() string {
	if c.DatabaseURL != "" {
		return c.DatabaseURL
	}

	connectionURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.DBUser, c.DBPassword),
		Host:   net.JoinHostPort(c.DBHost, strconv.Itoa(c.DBPort)),
		Path:   "/" + c.DBName,
	}
	query := connectionURL.Query()
	query.Set("sslmode", c.DBSSLMode)
	connectionURL.RawQuery = query.Encode()
	return connectionURL.String()
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}