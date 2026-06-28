package db

import (
	"os"
	"testing"

	"billing-api/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestInitDB(t *testing.T) {
	origDB := DB
	t.Cleanup(func() {
		DB = origDB
		os.Remove("billing.db")
	})

	InitDB()

	if DB == nil {
		t.Fatal("expected DB to be set after InitDB")
	}

	for _, table := range []string{"customers", "invoices", "payments"} {
		if !DB.Migrator().HasTable(table) {
			t.Errorf("expected table %q to exist after InitDB", table)
		}
	}
}

func TestMigration_CreatesExpectedTables(t *testing.T) {
	origDB := DB
	t.Cleanup(func() { DB = origDB })

	var err error
	DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open in-memory database: %v", err)
	}

	if err := DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{}); err != nil {
		t.Fatalf("auto-migrate failed: %v", err)
	}

	for _, table := range []string{"customers", "invoices", "payments"} {
		if !DB.Migrator().HasTable(table) {
			t.Errorf("expected table %q to exist after migration", table)
		}
	}
}

func TestMigration_CustomerCRUD(t *testing.T) {
	origDB := DB
	t.Cleanup(func() { DB = origDB })

	var err error
	DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open in-memory database: %v", err)
	}
	if err := DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{}); err != nil {
		t.Fatalf("auto-migrate failed: %v", err)
	}

	c := models.Customer{ID: "cust-1", Name: "Test", Email: "test@example.com"}
	if err := DB.Create(&c).Error; err != nil {
		t.Fatalf("failed to create customer: %v", err)
	}

	var fetched models.Customer
	if err := DB.First(&fetched, "id = ?", "cust-1").Error; err != nil {
		t.Fatalf("failed to fetch customer: %v", err)
	}
	if fetched.Name != "Test" {
		t.Errorf("expected name 'Test', got %q", fetched.Name)
	}
}

func TestMigration_InvoiceCRUD(t *testing.T) {
	origDB := DB
	t.Cleanup(func() { DB = origDB })

	var err error
	DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open in-memory database: %v", err)
	}
	if err := DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{}); err != nil {
		t.Fatalf("auto-migrate failed: %v", err)
	}

	DB.Create(&models.Customer{ID: "cust-1", Name: "C", Email: "c@test.com"})
	inv := models.Invoice{ID: "inv-1", CustomerID: "cust-1", Amount: 99.99, DueDate: "2026-12-31"}
	if err := DB.Create(&inv).Error; err != nil {
		t.Fatalf("failed to create invoice: %v", err)
	}

	var fetched models.Invoice
	if err := DB.First(&fetched, "id = ?", "inv-1").Error; err != nil {
		t.Fatalf("failed to fetch invoice: %v", err)
	}
	if fetched.Amount != 99.99 {
		t.Errorf("expected amount 99.99, got %f", fetched.Amount)
	}
}

func TestMigration_PaymentCRUD(t *testing.T) {
	origDB := DB
	t.Cleanup(func() { DB = origDB })

	var err error
	DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open in-memory database: %v", err)
	}
	if err := DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{}); err != nil {
		t.Fatalf("auto-migrate failed: %v", err)
	}

	pay := models.Payment{ID: "pay-1", InvoiceID: "inv-1", Amount: 50, Method: "cash"}
	if err := DB.Create(&pay).Error; err != nil {
		t.Fatalf("failed to create payment: %v", err)
	}

	var fetched models.Payment
	if err := DB.First(&fetched, "id = ?", "pay-1").Error; err != nil {
		t.Fatalf("failed to fetch payment: %v", err)
	}
	if fetched.Method != "cash" {
		t.Errorf("expected method 'cash', got %q", fetched.Method)
	}
}
