package models

import "time"

type User struct {
	ID          string    `json:"id"`
	Phone       string    `json:"phone"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	DateOfBirth string    `json:"date_of_birth"`
	Email       string    `json:"email,omitempty"`
	Token       string    `json:"-"`
	OTP         string    `json:"-"`
	OTPAttempts int       `json:"-"`
	Registered  bool      `json:"registered"`
	CreatedAt   time.Time `json:"created_at"`
}

type Account struct {
	ID       string  `json:"id"`
	UserID   string  `json:"user_id"`
	Balance  float64 `json:"balance"`
	Currency string  `json:"currency"`
	IBAN     string  `json:"iban"`
	Type     string  `json:"type"`
}

type Transaction struct {
	ID          string    `json:"id"`
	AccountID   string    `json:"account_id"`
	Amount      float64   `json:"amount"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Date        time.Time `json:"date"`
	Type        string    `json:"type"` // "credit" | "debit"
}
