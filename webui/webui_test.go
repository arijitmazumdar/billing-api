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
