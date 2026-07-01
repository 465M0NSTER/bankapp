package models_test

import (
	"testing"

	"bankapp/internal/models"
)

// ---- RegisterRequest ----

func TestRegisterRequest_Valid(t *testing.T) {
	req := models.RegisterRequest{Username: "alice", Email: "alice@example.com", Password: "secret123"}
	if err := req.Validate(); err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
}

func TestRegisterRequest_ShortUsername(t *testing.T) {
	req := models.RegisterRequest{Username: "ab", Email: "alice@example.com", Password: "secret123"}
	if err := req.Validate(); err == nil {
		t.Error("expected error for short username")
	}
}

func TestRegisterRequest_BadEmail(t *testing.T) {
	req := models.RegisterRequest{Username: "alice", Email: "not-an-email", Password: "secret123"}
	if err := req.Validate(); err == nil {
		t.Error("expected error for bad email")
	}
}

func TestRegisterRequest_ShortPassword(t *testing.T) {
	req := models.RegisterRequest{Username: "alice", Email: "alice@example.com", Password: "abc"}
	if err := req.Validate(); err == nil {
		t.Error("expected error for short password")
	}
}

// ---- LoginRequest ----

func TestLoginRequest_Valid(t *testing.T) {
	req := models.LoginRequest{Email: "alice@example.com", Password: "secret123"}
	if err := req.Validate(); err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
}

func TestLoginRequest_MissingPassword(t *testing.T) {
	req := models.LoginRequest{Email: "alice@example.com", Password: ""}
	if err := req.Validate(); err == nil {
		t.Error("expected error for empty password")
	}
}

// ---- CreateAccountRequest ----

func TestCreateAccountRequest_DefaultsToRUB(t *testing.T) {
	req := models.CreateAccountRequest{}
	if err := req.Validate(); err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if req.Currency != "RUB" {
		t.Errorf("expected RUB, got %s", req.Currency)
	}
}

func TestCreateAccountRequest_RejectsNonRUB(t *testing.T) {
	req := models.CreateAccountRequest{Currency: "USD"}
	if err := req.Validate(); err == nil {
		t.Error("expected error for non-RUB currency")
	}
}

// ---- TransferRequest ----

func TestTransferRequest_SameAccount(t *testing.T) {
	req := models.TransferRequest{FromAccountID: "aaa", ToAccountID: "aaa", Amount: 100}
	if err := req.Validate(); err == nil {
		t.Error("expected error for transfer to same account")
	}
}

func TestTransferRequest_ZeroAmount(t *testing.T) {
	req := models.TransferRequest{FromAccountID: "a", ToAccountID: "b", Amount: 0}
	if err := req.Validate(); err == nil {
		t.Error("expected error for zero amount")
	}
}

// ---- CreateCreditRequest ----

func TestCreateCreditRequest_InvalidTerm(t *testing.T) {
	req := models.CreateCreditRequest{AccountID: "acc1", Principal: 10000, TermMonths: 0}
	if err := req.Validate(); err == nil {
		t.Error("expected error for zero term")
	}
}

func TestCreateCreditRequest_NegativePrincipal(t *testing.T) {
	req := models.CreateCreditRequest{AccountID: "acc1", Principal: -100, TermMonths: 12}
	if err := req.Validate(); err == nil {
		t.Error("expected error for negative principal")
	}
}

// ---- MaskNumber ----

func TestMaskNumber(t *testing.T) {
	masked := models.MaskNumber("1234567890123456")
	expected := "************3456"
	if masked != expected {
		t.Errorf("expected %q, got %q", expected, masked)
	}
}
