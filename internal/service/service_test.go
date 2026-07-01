package service_test

import (
	"strings"
	"testing"

	"bankapp/internal/service"
)

// ---- Luhn ----

func TestGenerateCardNumber_ValidLuhn(t *testing.T) {
	for i := 0; i < 10; i++ {
		number, err := service.GenerateCardNumber()
		if err != nil {
			t.Fatalf("GenerateCardNumber error: %v", err)
		}
		if len(number) != 16 {
			t.Errorf("expected 16 digits, got %d", len(number))
		}
		if !service.ValidateLuhn(number) {
			t.Errorf("generated number %q failed Luhn check", number)
		}
	}
}

func TestValidateLuhn_KnownGood(t *testing.T) {
	// Well-known test card numbers that satisfy Luhn.
	good := []string{"4111111111111111", "5500005555555559"}
	for _, n := range good {
		if !service.ValidateLuhn(n) {
			t.Errorf("expected %s to pass Luhn", n)
		}
	}
}

func TestValidateLuhn_KnownBad(t *testing.T) {
	if service.ValidateLuhn("1234567890123456") {
		t.Error("expected 1234567890123456 to fail Luhn")
	}
}

// ---- HMAC ----

func TestHMAC_RoundTrip(t *testing.T) {
	secret := []byte("test-secret")
	data := "4111111111111111"
	sig := service.ComputeHMAC(data, secret)
	if !service.VerifyHMAC(data, sig, secret) {
		t.Error("HMAC round-trip failed")
	}
}

func TestHMAC_WrongSecret(t *testing.T) {
	sig := service.ComputeHMAC("data", []byte("secret1"))
	if service.VerifyHMAC("data", sig, []byte("secret2")) {
		t.Error("HMAC should not verify with different secret")
	}
}

func TestHMAC_TamperedData(t *testing.T) {
	secret := []byte("s")
	sig := service.ComputeHMAC("original", secret)
	if service.VerifyHMAC("tampered", sig, secret) {
		t.Error("HMAC should not verify tampered data")
	}
}

// ---- Password hashing ----

func TestHashPassword_RoundTrip(t *testing.T) {
	hash, err := service.HashPassword("mypassword")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if !service.ComparePassword(hash, "mypassword") {
		t.Error("password comparison failed for correct password")
	}
}

func TestHashPassword_WrongPassword(t *testing.T) {
	hash, _ := service.HashPassword("correct")
	if service.ComparePassword(hash, "wrong") {
		t.Error("wrong password should not match")
	}
}

// ---- CVV hashing ----

func TestHashCVV_RoundTrip(t *testing.T) {
	hash, err := service.HashCVV("123")
	if err != nil {
		t.Fatalf("HashCVV error: %v", err)
	}
	if !service.CompareCVV(hash, "123") {
		t.Error("CVV comparison failed for correct CVV")
	}
}

// ---- JWT ----

func TestJWT_RoundTrip(t *testing.T) {
	token, _, err := service.GenerateJWT("user-123", "secret")
	if err != nil {
		t.Fatalf("GenerateJWT error: %v", err)
	}
	userID, err := service.ParseJWT(token, "secret")
	if err != nil {
		t.Fatalf("ParseJWT error: %v", err)
	}
	if userID != "user-123" {
		t.Errorf("expected user-123, got %s", userID)
	}
}

func TestJWT_WrongSecret(t *testing.T) {
	token, _, _ := service.GenerateJWT("user-123", "correct-secret")
	_, err := service.ParseJWT(token, "wrong-secret")
	if err == nil {
		t.Error("expected error for wrong secret")
	}
}

func TestJWT_Malformed(t *testing.T) {
	_, err := service.ParseJWT("not.a.token", "secret")
	if err == nil {
		t.Error("expected error for malformed token")
	}
}

// ---- Annuity ----

func TestCalcAnnuityPayment_Basic(t *testing.T) {
	// 100 000 RUB, 12%, 12 months → ~8 884,88 RUB/month
	payment := service.CalcAnnuityPayment(100000, 12, 12)
	if payment < 8800 || payment > 9000 {
		t.Errorf("annuity payment out of expected range: %.2f", payment)
	}
}

func TestCalcAnnuityPayment_ZeroRate(t *testing.T) {
	payment := service.CalcAnnuityPayment(12000, 0, 12)
	if payment != 1000.00 {
		t.Errorf("expected 1000.00, got %.2f", payment)
	}
}

func TestRound2(t *testing.T) {
	cases := [][2]float64{
		{1.005, 1.01},
		{1.004, 1.00},
		{100.0, 100.0},
	}
	for _, c := range cases {
		got := service.Round2(c[0])
		// floating point: allow tiny difference
		diff := got - c[1]
		if diff < -0.005 || diff > 0.005 {
			t.Errorf("Round2(%.4f) = %.4f, want %.4f", c[0], got, c[1])
		}
	}
}

// ---- Card number prefix ----

func TestGenerateCardNumber_StartsWithBIN(t *testing.T) {
	n, _ := service.GenerateCardNumber()
	if !strings.HasPrefix(n, "4") {
		t.Errorf("expected BIN starting with 4, got %s", n)
	}
}
