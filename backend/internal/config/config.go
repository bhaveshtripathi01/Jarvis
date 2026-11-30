package config

import (
	"errors"
	"net"
	"net/url"
	"os"
)

func DatabaseURL() (string, error) {
	host := os.Getenv("POSTGRES_HOST")
	user := os.Getenv("POSTGRES_USER")
	password := os.Getenv("POSTGRES_PASSWORD")
	database := os.Getenv("POSTGRES_DB")
	if host == "" || user == "" || password == "" || database == "" {
		return "", errors.New("POSTGRES_HOST, POSTGRES_USER, POSTGRES_PASSWORD and POSTGRES_DB are required")
	}

	address := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, envOr("POSTGRES_PORT", "5432")),
		Path:     "/" + database,
		RawQuery: "sslmode=disable",
	}
	return address.String(), nil
}

func HTTPAddress() string {
	return envOr("HTTP_ADDR", "127.0.0.1:8080")
}

func RedisAddress() string {
	return envOr("REDIS_ADDR", "127.0.0.1:6379")
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
