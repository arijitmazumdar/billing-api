package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"billing-api/db"
	"billing-api/handlers"
	"billing-api/webui"

	"github.com/gin-gonic/gin"
)

func main() {
	// Default to release mode to suppress debug output in production.
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Initialize the database
	db.InitDB()

	// Set up the Gin router
	r := gin.Default()

	// Security headers middleware
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("X-Content-Type-Options", "nosniff")
		c.Writer.Header().Set("X-Frame-Options", "DENY")
		c.Writer.Header().Set("X-XSS-Protection", "1; mode=block")
		c.Next()
	})

	// CORS middleware — restrict to configured origins instead of wildcard.
	allowedOrigins := os.Getenv("CORS_ALLOWED_ORIGINS") // comma-separated list
	r.Use(func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && isOriginAllowed(origin, allowedOrigins) {
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
			c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key")
			c.Writer.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
			c.Writer.Header().Set("Vary", "Origin")
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	})

	// API key authentication for API routes.
	apiKey := os.Getenv("API_KEY")
	apiRoutes := r.Group("/")
	if apiKey != "" {
		apiRoutes.Use(apiKeyAuth(apiKey))
	}

	// Register the API endpoints behind auth.
	apiRoutes.GET("/customers", handlers.ListCustomers)
	apiRoutes.POST("/customers", handlers.CreateCustomer)
	apiRoutes.GET("/invoices", handlers.ListInvoices)
	apiRoutes.POST("/invoices", handlers.CreateInvoice)
	apiRoutes.GET("/payments", handlers.ListPayments)
	apiRoutes.POST("/payments", handlers.ProcessPayment)

	// Developer console — available only when explicitly enabled.
	if os.Getenv("ENABLE_DEV_CONSOLE") == "true" {
		webui.Register(r)
	}

	// Start the server
	log.Println("Server is running on http://localhost:8080")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("Failed to run server: %v", err)
	}
}

// apiKeyAuth returns middleware that validates the X-API-Key header.
func apiKeyAuth(expected string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-API-Key")
		if key == "" || key != expected {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid or missing API key"})
			return
		}
		c.Next()
	}
}

// isOriginAllowed checks origin against the comma-separated allowed list.
// An empty allowedOrigins string allows nothing (secure by default).
func isOriginAllowed(origin, allowedOrigins string) bool {
	if allowedOrigins == "" {
		return false
	}
	for _, allowed := range strings.Split(allowedOrigins, ",") {
		if strings.TrimSpace(allowed) == origin {
			return true
		}
	}
	return false
}
