package models

import (
	"errors"
	"time"
)

// Credit represents a row in the credits table.
type Credit struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	AccountID      string    `json:"account_id"`
	Principal      float64   `json:"principal"`
	InterestRate   float64   `json:"interest_rate"` // annual %
	TermMonths     int       `json:"term_months"`
	MonthlyPayment float64   `json:"monthly_payment"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
}

// PaymentSchedule represents a single installment row.
type PaymentSchedule struct {
	ID             string     `json:"id"`
	CreditID       string     `json:"credit_id"`
	PeriodNumber   int        `json:"period_number"`
	DueDate        time.Time  `json:"due_date"`
	Amount         float64    `json:"amount"`
	PrincipalPart  float64    `json:"principal_part"`
	InterestPart   float64    `json:"interest_part"`
	Paid           bool       `json:"paid"`
	PaidAt         *time.Time `json:"paid_at,omitempty"`
	Penalty        float64    `json:"penalty"`
}

// CreateCreditRequest is the payload for POST /credits.
type CreateCreditRequest struct {
	AccountID   string  `json:"account_id"`
	Principal   float64 `json:"principal"`
	TermMonths  int     `json:"term_months"`
}

func (r *CreateCreditRequest) Validate() error {
	if r.AccountID == "" {
		return errors.New("account_id is required")
	}
	if r.Principal <= 0 {
		return errors.New("principal must be positive")
	}
	if r.TermMonths <= 0 || r.TermMonths > 360 {
		return errors.New("term_months must be between 1 and 360")
	}
	return nil
}
