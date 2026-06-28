package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"billing-api/db"
	"billing-api/handlers"
	"billing-api/models"
	"billing-api/webui"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var baseURL string

// TestMain starts a real HTTP server on an ephemeral port with a temporary
// SQLite database so that every test exercises the full network stack.
func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)

	tmpDB, err := os.CreateTemp("", "billing-integration-*.db")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create temp db: %v\n", err)
		os.Exit(1)
	}
	tmpDBPath := tmpDB.Name()
	tmpDB.Close()
	defer os.Remove(tmpDBPath)

	db.DB, err = gorm.Open(sqlite.Open(tmpDBPath), &gorm.Config{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to open test db: %v\n", err)
		os.Exit(1)
	}

	if err := db.DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{}); err != nil {
		fmt.Fprintf(os.Stderr, "failed to migrate test db: %v\n", err)
		os.Exit(1)
	}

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

	r.GET("/customers", handlers.ListCustomers)
	r.POST("/customers", handlers.CreateCustomer)
	r.GET("/invoices", handlers.ListInvoices)
	r.POST("/invoices", handlers.CreateInvoice)
	r.GET("/payments", handlers.ListPayments)
	r.POST("/payments", handlers.ProcessPayment)
	webui.Register(r)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to listen: %v\n", err)
		os.Exit(1)
	}
	baseURL = fmt.Sprintf("http://127.0.0.1:%d", listener.Addr().(*net.TCPAddr).Port)

	srv := &http.Server{Handler: r}
	go func() { _ = srv.Serve(listener) }()

	// Wait for server readiness.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := net.DialTimeout("tcp", listener.Addr().String(), 100*time.Millisecond); err == nil {
			conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	code := m.Run()
	srv.Close()
	os.Exit(code)
}

// --- Helper functions ---

func postJSON(t *testing.T, path string, payload any) *http.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	resp, err := http.Post(baseURL+path, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	return resp
}

func getJSON(t *testing.T, path string) *http.Response {
	t.Helper()
	resp, err := http.Get(baseURL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return resp
}

func decodeBody(t *testing.T, resp *http.Response, dest any) {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if err := json.Unmarshal(data, dest); err != nil {
		t.Fatalf("decode body: %v (raw: %s)", err, string(data))
	}
}

func bodyString(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(data)
}

func createCustomerHelper(t *testing.T, name, email string) string {
	t.Helper()
	resp := postJSON(t, "/customers", map[string]string{"name": name, "email": email})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create customer: expected 201, got %d (%s)", resp.StatusCode, bodyString(t, resp))
	}
	var c models.Customer
	decodeBody(t, resp, &c)
	if c.ID == "" {
		t.Fatal("customer ID was empty")
	}
	return c.ID
}

func createInvoiceHelper(t *testing.T, customerID string, amount float64, dueDate string) string {
	t.Helper()
	resp := postJSON(t, "/invoices", map[string]any{
		"customerId": customerID,
		"amount":     amount,
		"dueDate":    dueDate,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create invoice: expected 201, got %d (%s)", resp.StatusCode, bodyString(t, resp))
	}
	var inv models.Invoice
	decodeBody(t, resp, &inv)
	if inv.ID == "" {
		t.Fatal("invoice ID was empty")
	}
	return inv.ID
}

func processPaymentHelper(t *testing.T, invoiceID string, amount float64, method string) string {
	t.Helper()
	resp := postJSON(t, "/payments", map[string]any{
		"invoiceId": invoiceID,
		"amount":    amount,
		"method":    method,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("process payment: expected 200, got %d (%s)", resp.StatusCode, bodyString(t, resp))
	}
	var pay models.Payment
	decodeBody(t, resp, &pay)
	if pay.ID == "" {
		t.Fatal("payment ID was empty")
	}
	return pay.ID
}

// =============================================================================
// Integration Tests
// =============================================================================

// TestFullBillingWorkflow exercises the complete lifecycle:
// create customer → create invoice → process payment → verify via list endpoints.
func TestFullBillingWorkflow(t *testing.T) {
	custID := createCustomerHelper(t, "Workflow Corp", "workflow@example.com")

	// Create an invoice for the customer.
	invID := createInvoiceHelper(t, custID, 500.00, "2026-12-31")

	// Process a partial payment.
	payID := processPaymentHelper(t, invID, 200.00, "credit_card")

	// Process remaining payment.
	payID2 := processPaymentHelper(t, invID, 300.00, "bank_transfer")

	if payID == payID2 {
		t.Fatal("expected distinct payment IDs for two payments")
	}

	// Verify via list endpoints.
	resp := getJSON(t, "/invoices?customerId="+custID)
	var invoices []models.Invoice
	decodeBody(t, resp, &invoices)
	if len(invoices) != 1 {
		t.Fatalf("expected 1 invoice for customer, got %d", len(invoices))
	}
	if invoices[0].ID != invID {
		t.Errorf("expected invoice ID %s, got %s", invID, invoices[0].ID)
	}

	resp = getJSON(t, "/payments?invoiceId="+invID)
	var payments []models.Payment
	decodeBody(t, resp, &payments)
	if len(payments) != 2 {
		t.Fatalf("expected 2 payments for invoice, got %d", len(payments))
	}

	var totalPaid float64
	for _, p := range payments {
		totalPaid += p.Amount
	}
	if totalPaid != 500.00 {
		t.Errorf("expected total paid 500.00, got %.2f", totalPaid)
	}
}

// TestCustomerListAfterMultipleCreations ensures the list endpoint accumulates data.
func TestCustomerListAfterMultipleCreations(t *testing.T) {
	// Get the baseline count.
	resp := getJSON(t, "/customers")
	var before []models.Customer
	decodeBody(t, resp, &before)
	baseCount := len(before)

	createCustomerHelper(t, "Customer A", "a@multi.com")
	createCustomerHelper(t, "Customer B", "b@multi.com")
	createCustomerHelper(t, "Customer C", "c@multi.com")

	resp = getJSON(t, "/customers")
	var after []models.Customer
	decodeBody(t, resp, &after)

	if len(after) != baseCount+3 {
		t.Errorf("expected %d customers, got %d", baseCount+3, len(after))
	}
}

// TestInvoiceFilterByCustomer verifies that filtering invoices by customerId
// only returns invoices belonging to that customer.
func TestInvoiceFilterByCustomer(t *testing.T) {
	custA := createCustomerHelper(t, "Filter Cust A", "filter-a@example.com")
	custB := createCustomerHelper(t, "Filter Cust B", "filter-b@example.com")

	createInvoiceHelper(t, custA, 100, "2026-06-01")
	createInvoiceHelper(t, custA, 200, "2026-06-02")
	createInvoiceHelper(t, custB, 300, "2026-06-03")

	resp := getJSON(t, "/invoices?customerId="+custA)
	var invoices []models.Invoice
	decodeBody(t, resp, &invoices)
	if len(invoices) < 2 {
		t.Fatalf("expected at least 2 invoices for custA, got %d", len(invoices))
	}
	for _, inv := range invoices {
		if inv.CustomerID != custA {
			t.Errorf("expected all invoices for customer %s, got one for %s", custA, inv.CustomerID)
		}
	}
}

// TestPaymentFilterByInvoice verifies that filtering payments by invoiceId works.
func TestPaymentFilterByInvoice(t *testing.T) {
	cust := createCustomerHelper(t, "Pay Filter Cust", "payfilter@example.com")
	invA := createInvoiceHelper(t, cust, 100, "2026-07-01")
	invB := createInvoiceHelper(t, cust, 200, "2026-07-02")

	processPaymentHelper(t, invA, 50, "cash")
	processPaymentHelper(t, invA, 50, "card")
	processPaymentHelper(t, invB, 100, "bank_transfer")

	resp := getJSON(t, "/payments?invoiceId="+invA)
	var payments []models.Payment
	decodeBody(t, resp, &payments)
	if len(payments) < 2 {
		t.Fatalf("expected at least 2 payments for invA, got %d", len(payments))
	}
	for _, p := range payments {
		if p.InvoiceID != invA {
			t.Errorf("expected all payments for invoice %s, got one for %s", invA, p.InvoiceID)
		}
	}
}

// TestCORSHeaders verifies that the CORS middleware sets the expected headers.
func TestCORSHeaders(t *testing.T) {
	// Regular GET should include CORS headers.
	resp := getJSON(t, "/customers")
	resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("expected CORS origin '*', got %q", got)
	}

	// Preflight OPTIONS request.
	req, err := http.NewRequest(http.MethodOptions, baseURL+"/customers", nil)
	if err != nil {
		t.Fatalf("create OPTIONS request: %v", err)
	}
	req.Header.Set("Origin", "http://frontend.example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	optResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("OPTIONS request: %v", err)
	}
	optResp.Body.Close()

	if optResp.StatusCode != http.StatusNoContent {
		t.Errorf("expected 204 for OPTIONS, got %d", optResp.StatusCode)
	}
	if got := optResp.Header.Get("Access-Control-Allow-Methods"); got != "GET,POST,OPTIONS" {
		t.Errorf("expected allow methods 'GET,POST,OPTIONS', got %q", got)
	}
}

// TestValidationErrors ensures proper error responses for invalid data across endpoints.
func TestValidationErrors(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		payload    any
		wantStatus int
		wantErr    string
	}{
		{
			name:       "customer missing name",
			method:     "POST",
			path:       "/customers",
			payload:    map[string]string{"email": "x@y.com"},
			wantStatus: http.StatusBadRequest,
			wantErr:    "Customer name is required",
		},
		{
			name:       "customer invalid email",
			method:     "POST",
			path:       "/customers",
			payload:    map[string]string{"name": "X", "email": "not-an-email"},
			wantStatus: http.StatusBadRequest,
			wantErr:    "Invalid email address format",
		},
		{
			name:       "invoice missing customerId",
			method:     "POST",
			path:       "/invoices",
			payload:    map[string]any{"amount": 10.0, "dueDate": "2026-01-01"},
			wantStatus: http.StatusBadRequest,
			wantErr:    "CustomerID is required",
		},
		{
			name:       "invoice zero amount",
			method:     "POST",
			path:       "/invoices",
			payload:    map[string]any{"customerId": "x", "amount": 0, "dueDate": "2026-01-01"},
			wantStatus: http.StatusBadRequest,
			wantErr:    "Invoice amount must be greater than zero",
		},
		{
			name:       "invoice bad date format",
			method:     "POST",
			path:       "/invoices",
			payload:    map[string]any{"customerId": "x", "amount": 10, "dueDate": "01/01/2026"},
			wantStatus: http.StatusBadRequest,
			wantErr:    "Invalid due date format",
		},
		{
			name:       "payment missing invoiceId",
			method:     "POST",
			path:       "/payments",
			payload:    map[string]any{"amount": 10.0, "method": "cash"},
			wantStatus: http.StatusBadRequest,
			wantErr:    "InvoiceID is required",
		},
		{
			name:       "payment zero amount",
			method:     "POST",
			path:       "/payments",
			payload:    map[string]any{"invoiceId": "x", "amount": 0, "method": "cash"},
			wantStatus: http.StatusBadRequest,
			wantErr:    "Payment amount must be greater than zero",
		},
		{
			name:       "payment missing method",
			method:     "POST",
			path:       "/payments",
			payload:    map[string]any{"invoiceId": "x", "amount": 10.0},
			wantStatus: http.StatusBadRequest,
			wantErr:    "Payment method is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := postJSON(t, tt.path, tt.payload)
			if resp.StatusCode != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, resp.StatusCode)
			}
			body := bodyString(t, resp)
			if !containsSubstring(body, tt.wantErr) {
				t.Errorf("expected body to contain %q, got %s", tt.wantErr, body)
			}
		})
	}
}

// TestReferentialIntegrity ensures creating an invoice for a non-existent customer
// and creating a payment for a non-existent invoice returns 404.
func TestReferentialIntegrity(t *testing.T) {
	t.Run("invoice for non-existent customer", func(t *testing.T) {
		resp := postJSON(t, "/invoices", map[string]any{
			"customerId": "non-existent-customer-id",
			"amount":     50.0,
			"dueDate":    "2026-08-01",
		})
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("expected 404, got %d", resp.StatusCode)
		}
		body := bodyString(t, resp)
		if !containsSubstring(body, "Customer not found") {
			t.Errorf("expected 'Customer not found' error, got %s", body)
		}
	})

	t.Run("payment for non-existent invoice", func(t *testing.T) {
		resp := postJSON(t, "/payments", map[string]any{
			"invoiceId": "non-existent-invoice-id",
			"amount":    50.0,
			"method":    "cash",
		})
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("expected 404, got %d", resp.StatusCode)
		}
		body := bodyString(t, resp)
		if !containsSubstring(body, "Invoice not found") {
			t.Errorf("expected 'Invoice not found' error, got %s", body)
		}
	})
}

// TestConcurrentCustomerCreation verifies the server handles concurrent requests
// without data corruption or race conditions.
func TestConcurrentCustomerCreation(t *testing.T) {
	const concurrency = 10
	var wg sync.WaitGroup
	ids := make(chan string, concurrency)

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			name := fmt.Sprintf("Concurrent User %d", n)
			email := fmt.Sprintf("concurrent%d@example.com", n)
			id := createCustomerHelper(t, name, email)
			ids <- id
		}(i)
	}
	wg.Wait()
	close(ids)

	seen := make(map[string]bool)
	for id := range ids {
		if seen[id] {
			t.Errorf("duplicate customer ID generated: %s", id)
		}
		seen[id] = true
	}
	if len(seen) != concurrency {
		t.Errorf("expected %d unique IDs, got %d", concurrency, len(seen))
	}
}

// TestWebUIDashboardLoads verifies the developer console UI responds with HTML.
func TestWebUIDashboardLoads(t *testing.T) {
	resp, err := http.Get(baseURL + "/ui")
	if err != nil {
		t.Fatalf("GET /ui: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /ui, got %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !containsSubstring(contentType, "text/html") {
		t.Errorf("expected Content-Type text/html, got %s", contentType)
	}

	body, _ := io.ReadAll(resp.Body)
	if !containsSubstring(string(body), "Billing") {
		t.Error("expected dashboard HTML to contain 'Billing'")
	}
}

// TestRootRedirectsToUI verifies the root path redirects to /ui.
func TestRootRedirectsToUI(t *testing.T) {
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusFound {
		t.Errorf("expected 302 redirect, got %d", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	if loc != "/ui" {
		t.Errorf("expected redirect to /ui, got %s", loc)
	}
}

// TestStaticAssetServing verifies the CSS asset endpoint responds correctly.
func TestStaticAssetServing(t *testing.T) {
	resp, err := http.Get(baseURL + "/ui/assets/style.css")
	if err != nil {
		t.Fatalf("GET /ui/assets/style.css: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for CSS, got %d", resp.StatusCode)
	}
	contentType := resp.Header.Get("Content-Type")
	if !containsSubstring(contentType, "text/css") {
		t.Errorf("expected Content-Type text/css, got %s", contentType)
	}
}

// TestInvoiceAmountPrecision ensures float amounts are handled accurately.
func TestInvoiceAmountPrecision(t *testing.T) {
	cust := createCustomerHelper(t, "Precision Cust", "precision@example.com")
	resp := postJSON(t, "/invoices", map[string]any{
		"customerId": cust,
		"amount":     99.99,
		"dueDate":    "2026-09-15",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
	var inv models.Invoice
	decodeBody(t, resp, &inv)
	if inv.Amount != 99.99 {
		t.Errorf("expected amount 99.99, got %f", inv.Amount)
	}
}

// TestMultiplePaymentMethods verifies various payment methods are accepted.
func TestMultiplePaymentMethods(t *testing.T) {
	cust := createCustomerHelper(t, "Methods Cust", "methods@example.com")
	inv := createInvoiceHelper(t, cust, 1000, "2026-10-01")

	methods := []string{"credit_card", "bank_transfer", "cash", "paypal", "crypto"}
	for _, method := range methods {
		resp := postJSON(t, "/payments", map[string]any{
			"invoiceId": inv,
			"amount":    10.0,
			"method":    method,
		})
		if resp.StatusCode != http.StatusOK {
			body := bodyString(t, resp)
			t.Errorf("payment with method %q: expected 200, got %d (%s)", method, resp.StatusCode, body)
			continue
		}
		var pay models.Payment
		decodeBody(t, resp, &pay)
		if pay.Method != method {
			t.Errorf("expected method %q, got %q", method, pay.Method)
		}
	}
}

// --- Utilities ---

func containsSubstring(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || findSubstring(s, sub))
}

func findSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
