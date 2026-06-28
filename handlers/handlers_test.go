package handlers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"billing-api/db"
	"billing-api/handlers"
	"billing-api/models"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	var err error
	db.DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic("failed to connect to test database")
	}

	err = db.DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{})
	if err != nil {
		panic("failed to migrate test database")
	}

	r := gin.Default()
	r.GET("/customers", handlers.ListCustomers)
	r.POST("/customers", handlers.CreateCustomer)
	r.GET("/invoices", handlers.ListInvoices)
	r.POST("/invoices", handlers.CreateInvoice)
	r.GET("/payments", handlers.ListPayments)
	r.POST("/payments", handlers.ProcessPayment)

	return r
}

func TestCreateCustomer(t *testing.T) {
	r := setupTestRouter()

	tests := []struct {
		name           string
		payload        string
		expectedStatus int
		checkResponse  func(*testing.T, *httptest.ResponseRecorder)
	}{
		{
			name:           "Valid Customer",
			payload:        `{"name": "Alice Smith", "email": "alice@example.com"}`,
			expectedStatus: http.StatusCreated,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				var customer models.Customer
				err := json.Unmarshal(w.Body.Bytes(), &customer)
				if err != nil {
					t.Fatalf("failed to unmarshal customer: %v", err)
				}
				if customer.ID == "" {
					t.Error("expected ID to be generated")
				}
				if customer.Name != "Alice Smith" {
					t.Errorf("expected Name to be 'Alice Smith', got %s", customer.Name)
				}
				if customer.Email != "alice@example.com" {
					t.Errorf("expected Email to be 'alice@example.com', got %s", customer.Email)
				}
			},
		},
		{
			name:           "Missing Name",
			payload:        `{"email": "alice@example.com"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Customer name is required") {
					t.Errorf("expected error message for missing name, got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Missing Email",
			payload:        `{"name": "Alice Smith"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Customer email is required") {
					t.Errorf("expected error message for missing email, got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Invalid Email format",
			payload:        `{"name": "Alice Smith", "email": "invalid-email"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Invalid email address format") {
					t.Errorf("expected error message for invalid email format, got %s", w.Body.String())
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req, _ := http.NewRequest("POST", "/customers", bytes.NewBufferString(tt.payload))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, w.Code)
			}
			if tt.checkResponse != nil {
				tt.checkResponse(t, w)
			}
		})
	}
}

func TestListCustomers(t *testing.T) {
	r := setupTestRouter()

	// Seed one customer
	c := models.Customer{ID: "test-uuid", Name: "Bob Jones", Email: "bob@example.com"}
	db.DB.Create(&c)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/customers", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var customers []models.Customer
	err := json.Unmarshal(w.Body.Bytes(), &customers)
	if err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if len(customers) != 1 {
		t.Fatalf("expected 1 customer, got %d", len(customers))
	}
	if customers[0].Name != "Bob Jones" {
		t.Errorf("expected name 'Bob Jones', got %s", customers[0].Name)
	}
}

func TestCreateInvoice(t *testing.T) {
	r := setupTestRouter()

	// Seed a customer for valid association
	customer := models.Customer{ID: "cust-123", Name: "Customer 1", Email: "cust1@example.com"}
	db.DB.Create(&customer)

	tests := []struct {
		name           string
		payload        string
		expectedStatus int
		checkResponse  func(*testing.T, *httptest.ResponseRecorder)
	}{
		{
			name:           "Valid Invoice",
			payload:        `{"customerId": "cust-123", "amount": 150.50, "dueDate": "2026-12-31"}`,
			expectedStatus: http.StatusCreated,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				var invoice models.Invoice
				err := json.Unmarshal(w.Body.Bytes(), &invoice)
				if err != nil {
					t.Fatalf("failed to unmarshal invoice: %v", err)
				}
				if invoice.ID == "" {
					t.Error("expected ID to be generated")
				}
				if invoice.CustomerID != "cust-123" {
					t.Errorf("expected customer ID to be 'cust-123', got %s", invoice.CustomerID)
				}
				if invoice.Amount != 150.50 {
					t.Errorf("expected amount to be 150.50, got %f", invoice.Amount)
				}
				if invoice.DueDate != "2026-12-31" {
					t.Errorf("expected due date to be '2026-12-31', got %s", invoice.DueDate)
				}
			},
		},
		{
			name:           "Customer Not Found",
			payload:        `{"customerId": "non-existent-cust", "amount": 100.0, "dueDate": "2026-12-31"}`,
			expectedStatus: http.StatusNotFound,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Customer not found") {
					t.Errorf("expected error message 'Customer not found', got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Missing CustomerID",
			payload:        `{"amount": 100.0, "dueDate": "2026-12-31"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "CustomerID is required") {
					t.Errorf("expected error message for missing customerID, got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Zero or Negative Amount",
			payload:        `{"customerId": "cust-123", "amount": -10.0, "dueDate": "2026-12-31"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Invoice amount must be greater than zero") {
					t.Errorf("expected error message for negative amount, got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Invalid Due Date format",
			payload:        `{"customerId": "cust-123", "amount": 100.0, "dueDate": "12-31-2026"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Invalid due date format, expected YYYY-MM-DD") {
					t.Errorf("expected error message for invalid due date, got %s", w.Body.String())
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req, _ := http.NewRequest("POST", "/invoices", bytes.NewBufferString(tt.payload))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, w.Code)
			}
			if tt.checkResponse != nil {
				tt.checkResponse(t, w)
			}
		})
	}
}

func TestListInvoices(t *testing.T) {
	r := setupTestRouter()

	customerA := models.Customer{ID: "cust-a", Name: "Customer A", Email: "a@example.com"}
	customerB := models.Customer{ID: "cust-b", Name: "Customer B", Email: "b@example.com"}
	db.DB.Create(&customerA)
	db.DB.Create(&customerB)

	invoices := []models.Invoice{
		{ID: "inv-a", CustomerID: "cust-a", Amount: 100, DueDate: "2026-12-01"},
		{ID: "inv-b", CustomerID: "cust-b", Amount: 200, DueDate: "2026-12-02"},
	}
	for _, invoice := range invoices {
		db.DB.Create(&invoice)
	}

	t.Run("lists all invoices", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/invoices", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}

		var got []models.Invoice
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 invoices, got %d", len(got))
		}
	})

	t.Run("filters by customerId", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/invoices?customerId=cust-a", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}

		var got []models.Invoice
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("expected 1 invoice, got %d", len(got))
		}
		if got[0].CustomerID != "cust-a" {
			t.Fatalf("expected customerId cust-a, got %s", got[0].CustomerID)
		}
	})
}

func TestProcessPayment(t *testing.T) {
	r := setupTestRouter()

	// Seed a customer and invoice
	customer := models.Customer{ID: "cust-123", Name: "Customer 1", Email: "cust1@example.com"}
	db.DB.Create(&customer)
	invoice := models.Invoice{ID: "inv-999", CustomerID: "cust-123", Amount: 500.0, DueDate: "2026-12-31"}
	db.DB.Create(&invoice)

	tests := []struct {
		name           string
		payload        string
		expectedStatus int
		checkResponse  func(*testing.T, *httptest.ResponseRecorder)
	}{
		{
			name:           "Valid Payment",
			payload:        `{"invoiceId": "inv-999", "amount": 250.0, "method": "credit_card"}`,
			expectedStatus: http.StatusOK,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				var payment models.Payment
				err := json.Unmarshal(w.Body.Bytes(), &payment)
				if err != nil {
					t.Fatalf("failed to unmarshal payment: %v", err)
				}
				if payment.ID == "" {
					t.Error("expected payment ID to be generated")
				}
				if payment.InvoiceID != "inv-999" {
					t.Errorf("expected invoiceID to be 'inv-999', got %s", payment.InvoiceID)
				}
				if payment.Amount != 250.0 {
					t.Errorf("expected amount to be 250.00, got %f", payment.Amount)
				}
				if payment.Method != "credit_card" {
					t.Errorf("expected method to be 'credit_card', got %s", payment.Method)
				}
			},
		},
		{
			name:           "Allow Second/Multiple Payments on same Invoice",
			payload:        `{"invoiceId": "inv-999", "amount": 100.0, "method": "bank_transfer"}`,
			expectedStatus: http.StatusOK,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				var payment models.Payment
				err := json.Unmarshal(w.Body.Bytes(), &payment)
				if err != nil {
					t.Fatalf("failed to unmarshal payment: %v", err)
				}
				if payment.ID == "" {
					t.Error("expected ID to be generated")
				}
			},
		},
		{
			name:           "Invoice Not Found",
			payload:        `{"invoiceId": "non-existent-inv", "amount": 100.0, "method": "cash"}`,
			expectedStatus: http.StatusNotFound,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Invoice not found") {
					t.Errorf("expected error message 'Invoice not found', got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Missing InvoiceID",
			payload:        `{"amount": 100.0, "method": "cash"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "InvoiceID is required") {
					t.Errorf("expected error message for missing invoiceID, got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Zero or Negative Amount",
			payload:        `{"invoiceId": "inv-999", "amount": 0.0, "method": "cash"}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Payment amount must be greater than zero") {
					t.Errorf("expected error message for invalid amount, got %s", w.Body.String())
				}
			},
		},
		{
			name:           "Missing Payment Method",
			payload:        `{"invoiceId": "inv-999", "amount": 50.0}`,
			expectedStatus: http.StatusBadRequest,
			checkResponse: func(t *testing.T, w *httptest.ResponseRecorder) {
				if !strings.Contains(w.Body.String(), "Payment method is required") {
					t.Errorf("expected error message for missing method, got %s", w.Body.String())
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req, _ := http.NewRequest("POST", "/payments", bytes.NewBufferString(tt.payload))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, w.Code)
			}
			if tt.checkResponse != nil {
				tt.checkResponse(t, w)
			}
		})
	}
}

func TestListPayments(t *testing.T) {
	r := setupTestRouter()

	customer := models.Customer{ID: "cust-1", Name: "Customer 1", Email: "cust1@example.com"}
	invoiceA := models.Invoice{ID: "inv-a", CustomerID: "cust-1", Amount: 100, DueDate: "2026-12-01"}
	invoiceB := models.Invoice{ID: "inv-b", CustomerID: "cust-1", Amount: 200, DueDate: "2026-12-02"}
	db.DB.Create(&customer)
	db.DB.Create(&invoiceA)
	db.DB.Create(&invoiceB)

	payments := []models.Payment{
		{ID: "pay-a", InvoiceID: "inv-a", Amount: 40, Method: "cash"},
		{ID: "pay-b", InvoiceID: "inv-b", Amount: 90, Method: "card"},
	}
	for _, payment := range payments {
		db.DB.Create(&payment)
	}

	t.Run("lists all payments", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/payments", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}

		var got []models.Payment
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 payments, got %d", len(got))
		}
	})

	t.Run("filters by invoiceId", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/payments?invoiceId=inv-a", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}

		var got []models.Payment
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("expected 1 payment, got %d", len(got))
		}
		if got[0].InvoiceID != "inv-a" {
			t.Fatalf("expected invoiceId inv-a, got %s", got[0].InvoiceID)
		}
	})
}

func TestCreateCustomer_MalformedJSON(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/customers", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestCreateInvoice_MalformedJSON(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/invoices", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestProcessPayment_MalformedJSON(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/payments", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestCreateInvoice_ZeroAmount(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/invoices", bytes.NewBufferString(`{"customerId": "cust-123", "amount": 0, "dueDate": "2026-12-31"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Invoice amount must be greater than zero") {
		t.Errorf("expected amount error, got %s", w.Body.String())
	}
}

func TestListCustomers_Empty(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/customers", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var customers []models.Customer
	if err := json.Unmarshal(w.Body.Bytes(), &customers); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(customers) != 0 {
		t.Errorf("expected 0 customers, got %d", len(customers))
	}
}

func TestListInvoices_Empty(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/invoices", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var invoices []models.Invoice
	if err := json.Unmarshal(w.Body.Bytes(), &invoices); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(invoices) != 0 {
		t.Errorf("expected 0 invoices, got %d", len(invoices))
	}
}

func TestListPayments_Empty(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/payments", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var payments []models.Payment
	if err := json.Unmarshal(w.Body.Bytes(), &payments); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(payments) != 0 {
		t.Errorf("expected 0 payments, got %d", len(payments))
	}
}

func TestProcessPayment_NegativeAmount(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/payments", bytes.NewBufferString(`{"invoiceId": "inv-1", "amount": -5, "method": "cash"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Payment amount must be greater than zero") {
		t.Errorf("expected amount error, got %s", w.Body.String())
	}
}

func TestCreateCustomer_InvalidJSON(t *testing.T) {
	r := setupTestRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/customers", bytes.NewBufferString(`not json at all`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}
