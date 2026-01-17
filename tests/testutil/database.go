package testutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func NewTestDB(t testing.TB) *gorm.DB {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	// ensure project root by walking up from tests directory
	migrationPath := filepath.Join(root, "..", "..", "migrations", "001_create_messages.sql")
	if _, err := os.Stat(migrationPath); err != nil {
		migrationPath = filepath.Join(root, "migrations", "001_create_messages.sql")
	}

	sql, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}

	if strings.EqualFold(os.Getenv("TEST_DB"), "postgres") {
		pgHost := getenvDefault("PGHOST", "localhost")
		pgPort := getenvDefault("PGPORT", "5432")
		pgUser := getenvDefault("PGUSER", "postgres")
		pgPass := getenvDefault("PGPASSWORD", "postgres")
		pgDB := getenvDefault("PGDATABASE", "notify_service")
		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable", pgHost, pgPort, pgUser, pgPass, pgDB)

		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if err != nil {
			t.Fatalf("open postgres: %v", err)
		}
		if err := db.Exec(string(sql)).Error; err != nil {
			t.Fatalf("exec migration: %v", err)
		}
		return db
	}

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	migrationSQL := string(sql)
	// make migration compatible with sqlite for tests
	migrationSQL = strings.ReplaceAll(migrationSQL, "BIGSERIAL", "INTEGER")
	migrationSQL = strings.ReplaceAll(migrationSQL, "JSONB", "JSON")
	migrationSQL = strings.ReplaceAll(migrationSQL, "NOW()", "CURRENT_TIMESTAMP")

	if err := db.Exec(migrationSQL).Error; err != nil {
		t.Fatalf("exec migration: %v", err)
	}

	return db
}

func CleanupDatabase(db *gorm.DB) {
	_ = db.Exec("DROP TABLE IF EXISTS messages").Error
}

func getenvDefault(key, def string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return def
}
