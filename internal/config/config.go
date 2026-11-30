// Package config reads settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// loopback is fixed so a setting can't make the API available to other devices.
const loopback = "127.0.0.1"

// API contains the API server's settings.
type API struct {
	// Addr is both the listening address and the only accepted Host header.
	Addr           string
	FrontendOrigin string
	DatabaseURL    string
}

// LoadDotEnv loads .env from the current directory if it exists. It doesn't
// replace environment variables that are already set.
func LoadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	// Parsing errors can include lines from .env, which may contain passwords.
	return errors.New("could not read .env")
}

// LoadAPI reads and checks the API server's settings.
func LoadAPI() (API, error) {
	databaseURL, err := required("DATABASE_URL")
	if err != nil {
		return API{}, err
	}

	port := valueOr("API_PORT", "8080")
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return API{}, errors.New("API_PORT must be a number from 1 to 65535")
	}

	origin := valueOr("FRONTEND_ORIGIN", "http://127.0.0.1:3000")
	if err := checkOrigin(origin); err != nil {
		return API{}, err
	}

	return API{
		Addr:           net.JoinHostPort(loopback, port),
		FrontendOrigin: origin,
		DatabaseURL:    databaseURL,
	}, nil
}

// MigratorDatabaseURL returns the database URL used to run migrations.
func MigratorDatabaseURL() (string, error) {
	return required("MIGRATOR_DATABASE_URL")
}

// checkOrigin requires the same format browsers use for the Origin header, as
// the API compares the two exactly.
func checkOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.Hostname() != loopback || origin != "http://"+u.Host {
		return fmt.Errorf("FRONTEND_ORIGIN must look like http://%s:3000, with no path or trailing slash", loopback)
	}
	return nil
}

func required(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is not set", name)
	}
	return value, nil
}

func valueOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
