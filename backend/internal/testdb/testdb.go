// Package testdb prepares the separate database used by the tests and the load test.
package testdb

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"gorm.io/gorm"

	"ticketapp/internal/database"
)

// Create drops the test database, creates it again with the real migrations, and
// opens it. It needs DATABASE_URL and TEST_DATABASE_URL.
func Create(ctx context.Context) (*gorm.DB, error) {
	testURL := os.Getenv("TEST_DATABASE_URL")
	parsed, err := url.Parse(testURL)
	if err != nil {
		return nil, errors.New("TEST_DATABASE_URL is not a valid URL")
	}
	// The database is dropped, so make sure it cannot be the real one.
	name := strings.TrimPrefix(parsed.Path, "/")
	if !strings.HasSuffix(name, "_test") || strings.Contains(name, `"`) {
		return nil, errors.New("TEST_DATABASE_URL must name a database that ends in _test")
	}

	admin, err := database.Open(os.Getenv("DATABASE_URL"), 1)
	if err != nil {
		return nil, fmt.Errorf("connect with DATABASE_URL: %w", err)
	}
	for _, statement := range []string{
		fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, name),
		fmt.Sprintf(`CREATE DATABASE "%s"`, name),
	} {
		if err := admin.WithContext(ctx).Exec(statement).Error; err != nil {
			return nil, err
		}
	}
	if sqlDB, err := admin.DB(); err == nil {
		sqlDB.Close()
	}

	db, err := database.Open(testURL, 20)
	if err != nil {
		return nil, err
	}
	if _, err := database.Migrate(ctx, db); err != nil {
		return nil, err
	}
	return db, nil
}
