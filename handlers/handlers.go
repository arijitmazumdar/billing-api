package handlers

import (
	"net/http"
	"net/mail"
	"time"

	"billing-api/db"
	"billing-api/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func ListInvoices(c *gin.Context) {
	var invoices []models.Invoice

	query := db.DB
	if customerID := c.Query("customerId"); customerID != "" {
		query = query.Where("customer_id = ?", customerID)
	}

	if err := query.Find(&invoices).Error; err != nil {
		RespondError(c, http.StatusInternalServerError, "Failed to list invoices")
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
		RespondError(c, http.StatusInternalServerError, "Failed to list payments")
		return
	}

	c.JSON(http.StatusOK, payments)
}

func ListCustomers(c *gin.Context) {
	var customers []models.Customer
	if err := db.DB.Find(&customers).Error; err != nil {
		RespondError(c, http.StatusInternalServerError, "Failed to list customers")
		return
	}
	c.JSON(http.StatusOK, customers)
}

func CreateCustomer(c *gin.Context) {
	var customer models.Customer
	if !BindJSON(c, &customer) {
		return
	}

	if customer.Name == "" {
		RespondError(c, http.StatusBadRequest, "Customer name is required")
		return
	}
	if customer.Email == "" {
		RespondError(c, http.StatusBadRequest, "Customer email is required")
		return
	}
	if _, err := mail.ParseAddress(customer.Email); err != nil {
		RespondError(c, http.StatusBadRequest, "Invalid email address format")
		return
	}

	customer.ID = uuid.New().String()
	if err := db.DB.Create(&customer).Error; err != nil {
		RespondError(c, http.StatusInternalServerError, "Failed to create customer")
		return
	}

	c.JSON(http.StatusCreated, customer)
}

func CreateInvoice(c *gin.Context) {
	var invoice models.Invoice
	if !BindJSON(c, &invoice) {
		return
	}

	if invoice.CustomerID == "" {
		RespondError(c, http.StatusBadRequest, "CustomerID is required")
		return
	}
	if invoice.Amount <= 0 {
		RespondError(c, http.StatusBadRequest, "Invoice amount must be greater than zero")
		return
	}
	if _, err := time.Parse("2006-01-02", invoice.DueDate); err != nil {
		RespondError(c, http.StatusBadRequest, "Invalid due date format, expected YYYY-MM-DD")
		return
	}

	var customer models.Customer
	if !RequireExists(c, &customer, invoice.CustomerID, "Customer not found") {
		return
	}

	invoice.ID = uuid.New().String()
	if err := db.DB.Create(&invoice).Error; err != nil {
		RespondError(c, http.StatusInternalServerError, "Failed to create invoice")
		return
	}

	c.JSON(http.StatusCreated, invoice)
}

func ProcessPayment(c *gin.Context) {
	var payment models.Payment
	if !BindJSON(c, &payment) {
		return
	}

	if payment.InvoiceID == "" {
		RespondError(c, http.StatusBadRequest, "InvoiceID is required")
		return
	}
	if payment.Amount <= 0 {
		RespondError(c, http.StatusBadRequest, "Payment amount must be greater than zero")
		return
	}
	if payment.Method == "" {
		RespondError(c, http.StatusBadRequest, "Payment method is required")
		return
	}

	var invoice models.Invoice
	if !RequireExists(c, &invoice, payment.InvoiceID, "Invoice not found") {
		return
	}

	payment.ID = uuid.New().String()
	if err := db.DB.Create(&payment).Error; err != nil {
		RespondError(c, http.StatusInternalServerError, "Failed to process payment")
		return
	}

	c.JSON(http.StatusOK, payment)
}
