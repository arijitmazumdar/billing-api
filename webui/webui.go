package webui

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"

	"billing-api/db"
	"billing-api/handlers"
	"billing-api/models"

	"github.com/gin-gonic/gin"
)

//go:embed templates/dashboard.html static/style.css
var assets embed.FS

type dashboardData struct {
	Customers     []models.Customer
	Invoices      []models.Invoice
	Payments      []models.Payment
	CustomerNames map[string]string
	InvoicePaid   map[string]float64
	Outstanding   float64
	Message       string
	Error         string
}

var dashboard = template.Must(template.New("dashboard.html").Funcs(template.FuncMap{
	"money": func(value float64) string { return fmt.Sprintf("%.2f", value) },
}).ParseFS(assets, "templates/dashboard.html"))

// Register adds the server-rendered developer console to the application.
func Register(r *gin.Engine) {
	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/ui") })
	r.GET("/ui", showDashboard)
	r.GET("/ui/assets/style.css", serveStyles)
	r.POST("/ui/customers", createCustomer)
	r.POST("/ui/invoices", createInvoice)
	r.POST("/ui/payments", createPayment)
}

func showDashboard(c *gin.Context) {
	data := dashboardData{
		CustomerNames: make(map[string]string),
		InvoicePaid:   make(map[string]float64),
		Message:       c.Query("message"),
		Error:         c.Query("error"),
	}

	if err := db.DB.Order("name").Find(&data.Customers).Error; err != nil {
		renderError(c, err)
		return
	}
	if err := db.DB.Order("due_date").Find(&data.Invoices).Error; err != nil {
		renderError(c, err)
		return
	}
	if err := db.DB.Find(&data.Payments).Error; err != nil {
		renderError(c, err)
		return
	}

	for _, customer := range data.Customers {
		data.CustomerNames[customer.ID] = customer.Name
	}
	for _, payment := range data.Payments {
		data.InvoicePaid[payment.InvoiceID] += payment.Amount
	}
	for _, invoice := range data.Invoices {
		remaining := invoice.Amount - data.InvoicePaid[invoice.ID]
		if remaining > 0 {
			data.Outstanding += remaining
		}
	}

	var buf bytes.Buffer
	if err := dashboard.ExecuteTemplate(&buf, "dashboard.html", data); err != nil {
		renderError(c, err)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", buf.Bytes())
}

func serveStyles(c *gin.Context) {
	content, err := assets.ReadFile("static/style.css")
	if err != nil {
		log.Printf("serveStyles: failed to read embedded stylesheet: %v", err)
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Data(http.StatusOK, "text/css; charset=utf-8", content)
}

func createCustomer(c *gin.Context) {
	submit(c, handlers.CreateCustomer, models.Customer{
		Name:  c.PostForm("name"),
		Email: c.PostForm("email"),
	}, "Customer created")
}

func createInvoice(c *gin.Context) {
	var amount float64
	if _, err := fmt.Sscan(c.PostForm("amount"), &amount); err != nil {
		redirect(c, "", "Invoice amount must be a number")
		return
	}
	submit(c, handlers.CreateInvoice, models.Invoice{
		CustomerID: c.PostForm("customerId"),
		Amount:     amount,
		DueDate:    c.PostForm("dueDate"),
	}, "Invoice created")
}

func createPayment(c *gin.Context) {
	var amount float64
	if _, err := fmt.Sscan(c.PostForm("amount"), &amount); err != nil {
		redirect(c, "", "Payment amount must be a number")
		return
	}
	submit(c, handlers.ProcessPayment, models.Payment{
		InvoiceID: c.PostForm("invoiceId"),
		Amount:    amount,
		Method:    c.PostForm("method"),
	}, "Payment recorded")
}

func submit(c *gin.Context, handler gin.HandlerFunc, payload any, message string) {
	body, err := json.Marshal(payload)
	if err != nil {
		redirect(c, "", err.Error())
		return
	}

	recorder := httptest.NewRecorder()
	apiContext, _ := gin.CreateTestContext(recorder)
	apiContext.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	apiContext.Request.Header.Set("Content-Type", "application/json")
	handler(apiContext)

	if recorder.Code < http.StatusOK || recorder.Code >= http.StatusMultipleChoices {
		var response struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || response.Error == "" {
			response.Error = "Request failed"
		}
		redirect(c, "", response.Error)
		return
	}
	redirect(c, message, "")
}

func redirect(c *gin.Context, message, errorMessage string) {
	query := url.Values{}
	if message != "" {
		query.Set("message", message)
	}
	if errorMessage != "" {
		query.Set("error", errorMessage)
	}
	location := "/ui"
	if encoded := query.Encode(); encoded != "" {
		location += "?" + encoded
	}
	c.Redirect(http.StatusSeeOther, location)
}

func renderError(c *gin.Context, err error) {
	c.String(http.StatusInternalServerError, "Developer console error: %v", err)
}
