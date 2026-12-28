// Package config reads settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config must not be logged: DatabaseURL contains a password.
type Config struct {
	DatabaseURL    string
	DBMaxOpenConns int
	Port           string
}

// Load reads the environment, plus a .env file in the working directory if there
// is one. Variables that are already set win over the file.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("read .env: %w", err)
	}

	cfg := Config{
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		DBMaxOpenConns: 20,
		Port:           os.Getenv("PORT"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set (copy .env.example to .env)")
	}
	if value := os.Getenv("DB_MAX_OPEN_CONNS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return Config{}, errors.New("DB_MAX_OPEN_CONNS must be a positive whole number")
		}
		cfg.DBMaxOpenConns = n
	}
	if cfg.Port == "" {
		cfg.Port = "3001"
	}
	return cfg, nil
}
