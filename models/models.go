package models

type Customer struct {
	ID    string `gorm:"primaryKey" json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Invoice struct {
	ID         string  `gorm:"primaryKey" json:"id"`
	CustomerID string  `json:"customerId"`
	Amount     float64 `json:"amount"`
	DueDate    string  `json:"dueDate"` // Using string for date format
}

type Payment struct {
	ID        string  `gorm:"primaryKey" json:"id"`
	InvoiceID string  `json:"invoiceId"`
	Amount    float64 `json:"amount"`
	Method    string  `json:"method"`
}

