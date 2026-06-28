package testutil

import (
	"testing"

	"billing-api/db"
	"billing-api/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// SetupTestDB initializes an in-memory SQLite database with all model
// migrations applied and assigns it to db.DB. Call this at the start of each
// test that needs database access.
func SetupTestDB(t *testing.T) {
	t.Helper()
	var err error
	db.DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to connect to test database: %v", err)
	}

	if err := db.DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}
}
