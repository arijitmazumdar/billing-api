package handlers

import (
	"errors"
	"net/http"
	"net/mail"
	"time"

	"billing-api/db"
	"billing-api/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	maxNameLength   = 200
	maxEmailLength  = 254
	maxMethodLength = 50
	maxAmountValue  = 100_000_000 // reasonable upper limit
)

var allowedPaymentMethods = map[string]bool{
	"card":          true,
	"bank_transfer": true,
	"cash":          true,
	"credit_card":   true,
}

func ListInvoices(c *gin.Context) {
	var invoices []models.Invoice

	query := db.DB
	if customerID := c.Query("customerId"); customerID != "" {
		query = query.Where("customer_id = ?", customerID)
	}

	if err := query.Find(&invoices).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list invoices"})
		return
	}

	c.JSON(http.StatusOK, invoices)
}

func ListPayments(c *gin.Context) {
	var payments []models.Payment

	query := db.DB
	if invoiceID := c.Query("invoiceId"); invoiceID != "" {
		query = query.Where("invoice_id = ?", invoiceID)
	}

	if err := query.Find(&payments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list payments"})
		return
	}

	c.JSON(http.StatusOK, payments)
}

func ListCustomers(c *gin.Context) {
	var customers []models.Customer
	result := db.DB.Find(&customers)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list customers"})
		return
	}
	c.JSON(http.StatusOK, customers)
}

func CreateCustomer(c *gin.Context) {
	var customer models.Customer
	if err := c.ShouldBindJSON(&customer); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if customer.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Customer name is required"})
		return
	}
	if len(customer.Name) > maxNameLength {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Customer name exceeds maximum length"})
		return
	}
	if customer.Email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Customer email is required"})
		return
	}
	if len(customer.Email) > maxEmailLength {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Customer email exceeds maximum length"})
		return
	}
	if _, err := mail.ParseAddress(customer.Email); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid email address format"})
		return
	}

	customer.ID = uuid.New().String()
	result := db.DB.Create(&customer)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create customer"})
		return
	}

	c.JSON(http.StatusCreated, customer)
}

func CreateInvoice(c *gin.Context) {
	var invoice models.Invoice
	if err := c.ShouldBindJSON(&invoice); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if invoice.CustomerID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "CustomerID is required"})
		return
	}
	if invoice.Amount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invoice amount must be greater than zero"})
		return
	}
	if invoice.Amount > maxAmountValue {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invoice amount exceeds maximum allowed value"})
		return
	}
	if _, err := time.Parse("2006-01-02", invoice.DueDate); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid due date format, expected YYYY-MM-DD"})
		return
	}

	// Verify customer exists
	var customer models.Customer
	if err := db.DB.First(&customer, "id = ?", invoice.CustomerID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Customer not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		}
		return
	}

	invoice.ID = uuid.New().String()
	result := db.DB.Create(&invoice)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create invoice"})
		return
	}

	c.JSON(http.StatusCreated, invoice)
}

func ProcessPayment(c *gin.Context) {
	var payment models.Payment
	if err := c.ShouldBindJSON(&payment); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if payment.InvoiceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "InvoiceID is required"})
		return
	}
	if payment.Amount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payment amount must be greater than zero"})
		return
	}
	if payment.Amount > maxAmountValue {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payment amount exceeds maximum allowed value"})
		return
	}
	if payment.Method == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payment method is required"})
		return
	}
	if !allowedPaymentMethods[payment.Method] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payment method"})
		return
	}

	// Verify invoice exists
	var invoice models.Invoice
	if err := db.DB.First(&invoice, "id = ?", payment.InvoiceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Invoice not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		}
		return
	}

	payment.ID = uuid.New().String()
	result := db.DB.Create(&payment)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process payment"})
		return
	}

	c.JSON(http.StatusOK, payment)
}
