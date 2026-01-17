package repository

import (
	"testing"

	"notify-service/internal/config"
)

func TestBuildDSN(t *testing.T) {
	cfg := config.DatabaseConfig{
		Host:     "localhost",
		Port:     5432,
		User:     "postgres",
		Password: "postgres",
		DBName:   "notify_service",
	}

	dsn := BuildDSN(cfg)
	expected := "host=localhost port=5432 user=postgres password=postgres dbname=notify_service sslmode=disable"
	if dsn != expected {
		t.Fatalf("expected dsn %q, got %q", expected, dsn)
	}
}
