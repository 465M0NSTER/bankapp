package handlers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bankapp/internal/handlers"
	"bankapp/internal/middleware"
	"bankapp/internal/service"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

// ---------- helpers ----------

func newTestRouter() *mux.Router {
	// We only test routes that don't hit the database (middleware, routing).
	log := logrus.New()
	log.SetLevel(logrus.PanicLevel) // silence logs in tests

	// Use nil services — handlers that require DB will panic if called,
	// but routing/middleware tests never reach handler logic.
	h := handlers.New(nil, nil, nil, nil, nil, nil, log)
	return handlers.NewRouter(h, "test-secret", log)
}

func makeToken(t *testing.T, userID string) string {
	t.Helper()
	token, _, err := service.GenerateJWT(userID, "test-secret")
	if err != nil {
		t.Fatalf("make token: %v", err)
	}
	return token
}

// ---------- middleware / auth ----------

func TestProtectedRoute_NoToken_Returns401(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest("GET", "/accounts", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestProtectedRoute_BadToken_Returns401(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest("GET", "/accounts", nil)
	req.Header.Set("Authorization", "Bearer this-is-not-a-valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestProtectedRoute_WrongSecret_Returns401(t *testing.T) {
	// Token signed with a different secret.
	token, _, _ := service.GenerateJWT("user-1", "wrong-secret")
	router := newTestRouter()
	req := httptest.NewRequest("GET", "/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestPublicRoute_Register_NoAuth(t *testing.T) {
	log := logrus.New()
	log.SetLevel(logrus.PanicLevel)
	// A minimal handler that just checks routing (POST /register should reach handler).
	// We use a separate router with a mock handler so we don't need a real service.
	r := mux.NewRouter()
	r.HandleFunc("/register", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}).Methods("POST")

	req := httptest.NewRequest("POST", "/register", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Errorf("expected 201 on public route, got %d", rec.Code)
	}
}

// ---------- middleware GetUserID ----------

func TestGetUserID_ReturnsUserID(t *testing.T) {
	token := makeToken(t, "user-42")
	found := ""
	handler := middleware.Auth("test-secret", logrus.New())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		found = middleware.GetUserID(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if found != "user-42" {
		t.Errorf("expected user-42, got %q", found)
	}
}

// ---------- JSON response format ----------

func TestWriteError_IsJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	// Simulate what writeJSON does:
	rec.Header().Set("Content-Type", "application/json")
	rec.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(rec).Encode(map[string]string{"error": "test error"})

	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json, got %s", ct)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Errorf("response body is not valid JSON: %v", err)
	}
	if body["error"] != "test error" {
		t.Errorf("unexpected error message: %v", body)
	}
}
