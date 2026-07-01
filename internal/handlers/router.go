package handlers

import (
	"bankapp/internal/middleware"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

// NewRouter creates the gorilla/mux router with all routes wired up.
// Public routes do not require authentication.
// Protected routes use the JWT middleware.
func NewRouter(h *Handler, jwtSecret string, log *logrus.Logger) *mux.Router {
	r := mux.NewRouter()

	// ---------- Public ----------
	r.HandleFunc("/register", h.Register).Methods("POST")
	r.HandleFunc("/login", h.Login).Methods("POST")

	// ---------- Protected ----------
	auth := r.PathPrefix("/").Subrouter()
	auth.Use(middleware.Auth(jwtSecret, log))

	// Accounts
	auth.HandleFunc("/accounts", h.CreateAccount).Methods("POST")
	auth.HandleFunc("/accounts", h.GetUserAccounts).Methods("GET")
	auth.HandleFunc("/accounts/{accountId}/deposit", h.Deposit).Methods("POST")
	auth.HandleFunc("/accounts/{accountId}/withdraw", h.Withdraw).Methods("POST")
	auth.HandleFunc("/accounts/{accountId}/cards", h.ListCards).Methods("GET")
	auth.HandleFunc("/accounts/{accountId}/predict", h.PredictBalance).Methods("GET")

	// Transfers
	auth.HandleFunc("/transfer", h.Transfer).Methods("POST")

	// Cards
	auth.HandleFunc("/cards", h.IssueCard).Methods("POST")
	auth.HandleFunc("/cards/pay", h.PayWithCard).Methods("POST")

	// Credits
	auth.HandleFunc("/credits", h.CreateCredit).Methods("POST")
	auth.HandleFunc("/credits", h.ListCredits).Methods("GET")
	auth.HandleFunc("/credits/{creditId}/schedule", h.GetCreditSchedule).Methods("GET")

	// Analytics
	auth.HandleFunc("/analytics", h.GetAnalytics).Methods("GET")

	return r
}
