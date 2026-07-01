package models

import (
	"errors"
	"time"
)

// Account represents a bank account row.
type Account struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Currency  string    `json:"currency"`
	Balance   float64   `json:"balance"`
	IsCredit  bool      `json:"is_credit"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateAccountRequest is the payload for POST /accounts.
type CreateAccountRequest struct {
	Currency string `json:"currency"`
}

func (r *CreateAccountRequest) Validate() error {
	if r.Currency == "" {
		r.Currency = "RUB"
	}
	if r.Currency != "RUB" {
		return errors.New("only RUB currency is supported")
	}
	return nil
}

// DepositRequest / WithdrawRequest are used to adjust account balance.
type DepositRequest struct {
	Amount float64 `json:"amount"`
}

func (r *DepositRequest) Validate() error {
	if r.Amount <= 0 {
		return errors.New("amount must be positive")
	}
	return nil
}

type WithdrawRequest struct {
	Amount float64 `json:"amount"`
}

func (r *WithdrawRequest) Validate() error {
	if r.Amount <= 0 {
		return errors.New("amount must be positive")
	}
	return nil
}

// TransferRequest is the payload for POST /transfer.
type TransferRequest struct {
	FromAccountID string  `json:"from_account_id"`
	ToAccountID   string  `json:"to_account_id"`
	Amount        float64 `json:"amount"`
}

func (r *TransferRequest) Validate() error {
	if r.FromAccountID == "" || r.ToAccountID == "" {
		return errors.New("from_account_id and to_account_id are required")
	}
	if r.FromAccountID == r.ToAccountID {
		return errors.New("cannot transfer to the same account")
	}
	if r.Amount <= 0 {
		return errors.New("amount must be positive")
	}
	return nil
}
