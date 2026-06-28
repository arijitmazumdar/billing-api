package db

import (
	"log"

	"billing-api/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

func InitDB() {
	var err error
	DB, err = gorm.Open(sqlite.Open("billing.db"), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}

	err = DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{})
	if err != nil {
		log.Fatalf("failed to auto migrate database: %v", err)
	}
}
