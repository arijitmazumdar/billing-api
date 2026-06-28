package webui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"billing-api/db"
	"billing-api/models"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	var err error
	db.DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DB.AutoMigrate(&models.Customer{}, &models.Invoice{}, &models.Payment{}); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	Register(r)
	return r
}

func TestDashboard(t *testing.T) {
	r := setupRouter(t)
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ui", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "Billing API") {
		t.Fatal("expected dashboard HTML")
	}
}

func TestCreateCustomerFromConsole(t *testing.T) {
	r := setupRouter(t)
	form := url.Values{"name": {"Test User"}, "email": {"test@example.com"}}
	request := httptest.NewRequest(http.MethodPost, "/ui/customers", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", recorder.Code)
	}
	var count int64
	db.DB.Model(&models.Customer{}).Count(&count)
	if count != 1 {
		t.Fatalf("expected one customer, got %d", count)
	}
}

func TestCreateCustomerFromConsole_ValidationError(t *testing.T) {
	r := setupRouter(t)
	form := url.Values{"name": {""}, "email": {"test@example.com"}}
	request := httptest.NewRequest(http.MethodPost, "/ui/customers", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if !strings.Contains(loc, "error=") {
		t.Errorf("expected error query parameter in redirect, got %s", loc)
	}
}

func TestCreateInvoiceFromConsole(t *testing.T) {
	r := setupRouter(t)

	db.DB.Create(&models.Customer{ID: "cust-ui-1", Name: "UI Cust", Email: "ui@test.com"})

	form := url.Values{
		"customerId": {"cust-ui-1"},
		"amount":     {"100.50"},
		"dueDate":    {"2026-12-31"},
	}
	request := httptest.NewRequest(http.MethodPost, "/ui/invoices", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if !strings.Contains(loc, "message=") {
		t.Errorf("expected success message in redirect, got %s", loc)
	}

	var count int64
	db.DB.Model(&models.Invoice{}).Count(&count)
	if count != 1 {
		t.Fatalf("expected one invoice, got %d", count)
	}
}

func TestCreateInvoiceFromConsole_InvalidAmount(t *testing.T) {
	r := setupRouter(t)
	form := url.Values{
		"customerId": {"cust-1"},
		"amount":     {"not-a-number"},
		"dueDate":    {"2026-12-31"},
	}
	request := httptest.NewRequest(http.MethodPost, "/ui/invoices", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if !strings.Contains(loc, "error=") {
		t.Errorf("expected error in redirect for invalid amount, got %s", loc)
	}
}

func TestCreateInvoiceFromConsole_ValidationError(t *testing.T) {
	r := setupRouter(t)
	form := url.Values{
		"customerId": {""},
		"amount":     {"100"},
		"dueDate":    {"2026-12-31"},
	}
	request := httptest.NewRequest(http.MethodPost, "/ui/invoices", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if !strings.Contains(loc, "error=") {
		t.Errorf("expected error in redirect for missing customerId, got %s", loc)
	}
}

func TestCreatePaymentFromConsole(t *testing.T) {
	r := setupRouter(t)

	db.DB.Create(&models.Customer{ID: "cust-p1", Name: "Pay Cust", Email: "pay@test.com"})
	db.DB.Create(&models.Invoice{ID: "inv-p1", CustomerID: "cust-p1", Amount: 200, DueDate: "2026-12-31"})

	form := url.Values{
		"invoiceId": {"inv-p1"},
		"amount":    {"75.00"},
		"method":    {"credit_card"},
	}
	request := httptest.NewRequest(http.MethodPost, "/ui/payments", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if !strings.Contains(loc, "message=") {
		t.Errorf("expected success message in redirect, got %s", loc)
	}

	var count int64
	db.DB.Model(&models.Payment{}).Count(&count)
	if count != 1 {
		t.Fatalf("expected one payment, got %d", count)
	}
}

func TestCreatePaymentFromConsole_InvalidAmount(t *testing.T) {
	r := setupRouter(t)
	form := url.Values{
		"invoiceId": {"inv-1"},
		"amount":    {"abc"},
		"method":    {"cash"},
	}
	request := httptest.NewRequest(http.MethodPost, "/ui/payments", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if !strings.Contains(loc, "error=") {
		t.Errorf("expected error in redirect for invalid amount, got %s", loc)
	}
}

func TestCreatePaymentFromConsole_ValidationError(t *testing.T) {
	r := setupRouter(t)
	form := url.Values{
		"invoiceId": {""},
		"amount":    {"50"},
		"method":    {"cash"},
	}
	request := httptest.NewRequest(http.MethodPost, "/ui/payments", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if !strings.Contains(loc, "error=") {
		t.Errorf("expected error in redirect for missing invoiceId, got %s", loc)
	}
}

func TestServeStyles(t *testing.T) {
	r := setupRouter(t)
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ui/assets/style.css", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	ct := recorder.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/css") {
		t.Errorf("expected text/css content type, got %s", ct)
	}
	if recorder.Body.Len() == 0 {
		t.Error("expected non-empty CSS body")
	}
}

func TestRootRedirectsToUI(t *testing.T) {
	r := setupRouter(t)
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", recorder.Code)
	}
	loc := recorder.Header().Get("Location")
	if loc != "/ui" {
		t.Errorf("expected redirect to /ui, got %s", loc)
	}
}

func TestDashboardWithSeededData(t *testing.T) {
	r := setupRouter(t)

	db.DB.Create(&models.Customer{ID: "c1", Name: "Alice", Email: "alice@test.com"})
	db.DB.Create(&models.Invoice{ID: "i1", CustomerID: "c1", Amount: 200, DueDate: "2026-06-01"})
	db.DB.Create(&models.Payment{ID: "p1", InvoiceID: "i1", Amount: 50, Method: "cash"})

	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ui", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "Alice") {
		t.Error("expected dashboard to contain customer name")
	}
}

func TestDashboardWithMessageAndError(t *testing.T) {
	r := setupRouter(t)

	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ui?message=Success&error=Oops", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "Success") {
		t.Error("expected dashboard to show success message")
	}
	if !strings.Contains(body, "Oops") {
		t.Error("expected dashboard to show error message")
	}
}
