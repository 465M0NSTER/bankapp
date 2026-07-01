package models

import "time"

const (
	TxTypeDeposit       = "deposit"
	TxTypeWithdraw      = "withdraw"
	TxTypeTransfer      = "transfer"
	TxTypeCardPayment   = "card_payment"
	TxTypeCreditPayment = "credit_payment"
	TxTypePenalty       = "penalty"
)

// Transaction represents a row in the transactions table.
type Transaction struct {
	ID            string    `json:"id"`
	FromAccountID *string   `json:"from_account_id,omitempty"`
	ToAccountID   *string   `json:"to_account_id,omitempty"`
	Amount        float64   `json:"amount"`
	Type          string    `json:"type"`
	Description   string    `json:"description"`
	CreatedAt     time.Time `json:"created_at"`
}
