package main

import (
	"log"
	"net/http"

	"billing-api/db"
	"billing-api/handlers"
	"billing-api/webui"

	"github.com/gin-gonic/gin"
)

func main() {
	// Initialize the database
	db.InitDB()

	// Set up the Gin router
	r := gin.Default()
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	})

	// Register the endpoints
	r.GET("/customers", handlers.ListCustomers)
	r.POST("/customers", handlers.CreateCustomer)
	r.GET("/invoices", handlers.ListInvoices)
	r.POST("/invoices", handlers.CreateInvoice)
	r.GET("/payments", handlers.ListPayments)
	r.POST("/payments", handlers.ProcessPayment)
	webui.Register(r)

	// Start the server
	log.Println("Server is running on http://localhost:8080")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("Failed to run server: %v", err)
	}
}
