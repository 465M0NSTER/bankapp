package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"

	"golang.org/x/crypto/bcrypt"
)

// ComputeHMAC returns a hex-encoded HMAC-SHA256 signature, used to verify
// the integrity of sensitive card data.
func ComputeHMAC(data string, secret []byte) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

// VerifyHMAC checks that the given signature matches the data.
func VerifyHMAC(data, signature string, secret []byte) bool {
	expected := ComputeHMAC(data, secret)
	return hmac.Equal([]byte(expected), []byte(signature))
}

// HashCVV hashes a card CVV using bcrypt.
func HashCVV(cvv string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(cvv), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash cvv: %w", err)
	}
	return string(hashed), nil
}

// CompareCVV checks a plaintext CVV against its bcrypt hash.
func CompareCVV(hash, cvv string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(cvv)) == nil
}

// HashPassword hashes a user password using bcrypt.
func HashPassword(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hashed), nil
}

// ComparePassword checks a plaintext password against its bcrypt hash.
func ComparePassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateCardNumber produces a 16-digit number that passes the Luhn check,
// prefixed with a fictitious BIN so it's clearly not a real network's range.
func GenerateCardNumber() (string, error) {
	const bin = "400000" // generic test-range BIN (Visa-like, non-issuable)
	digits := make([]byte, 16)
	copy(digits, bin)

	for i := len(bin); i < 15; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", fmt.Errorf("generate digit: %w", err)
		}
		digits[i] = byte('0' + n.Int64())
	}
	// compute Luhn check digit for the first 15 digits
	checkDigit := luhnCheckDigit(string(digits[:15]))
	digits[15] = byte('0' + checkDigit)
	return string(digits), nil
}

// luhnCheckDigit computes the check digit so that the full number passes Luhn.
func luhnCheckDigit(numberWithoutCheck string) int {
	sum := 0
	alternate := true // rightmost digit of the 15 becomes doubled first
	for i := len(numberWithoutCheck) - 1; i >= 0; i-- {
		d := int(numberWithoutCheck[i] - '0')
		if alternate {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alternate = !alternate
	}
	return (10 - (sum % 10)) % 10
}

// ValidateLuhn checks that a card number passes the Luhn algorithm.
func ValidateLuhn(number string) bool {
	sum := 0
	alternate := false
	for i := len(number) - 1; i >= 0; i-- {
		if number[i] < '0' || number[i] > '9' {
			return false
		}
		d := int(number[i] - '0')
		if alternate {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alternate = !alternate
	}
	return sum%10 == 0
}
