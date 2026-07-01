package models

import "time"

// Card represents a row in the cards table. Sensitive fields are stored
// encrypted/hashed in the DB; this struct is used both for DB scanning
// (encrypted form) and for API responses (decrypted form, owner only).
type Card struct {
	ID        string    `json:"id"`
	AccountID string    `json:"account_id"`
	NumberEnc string    `json:"-"`
	ExpiryEnc string    `json:"-"`
	CVVHash   string    `json:"-"`
	HMACSign  string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

// CardView is what gets returned to the client - never includes CVV.
type CardView struct {
	ID        string    `json:"id"`
	AccountID string    `json:"account_id"`
	Number    string    `json:"number"` // masked or full, decrypted for owner
	Expiry    string    `json:"expiry"`
	CreatedAt time.Time `json:"created_at"`
}

// MaskNumber returns a card number masked except for the last 4 digits.
func MaskNumber(number string) string {
	if len(number) < 4 {
		return number
	}
	masked := make([]byte, len(number))
	for i := range number {
		if i < len(number)-4 {
			masked[i] = '*'
		} else {
			masked[i] = number[i]
		}
	}
	return string(masked)
}

// IssueCardRequest is the payload for POST /cards.
type IssueCardRequest struct {
	AccountID string `json:"account_id"`
}

// PayWithCardRequest is the payload for a card payment operation.
type PayWithCardRequest struct {
	CardID      string  `json:"card_id"`
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
}

func (r *PayWithCardRequest) Validate() error {
	if r.CardID == "" {
		return errInvalid("card_id is required")
	}
	if r.Amount <= 0 {
		return errInvalid("amount must be positive")
	}
	return nil
}

func errInvalid(msg string) error {
	return &validationError{msg}
}

type validationError struct{ msg string }

func (e *validationError) Error() string { return e.msg }
