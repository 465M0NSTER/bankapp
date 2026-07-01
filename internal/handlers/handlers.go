package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"bankapp/internal/middleware"
	"bankapp/internal/models"
	"bankapp/internal/repository"
	"bankapp/internal/service"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

// Handler holds all service dependencies and implements HTTP handler methods.
type Handler struct {
	auth      *service.AuthService
	accounts  *service.AccountService
	cards     *service.CardService
	credits   *service.CreditService
	analytics *service.AnalyticsService
	email     *service.EmailService
	log       *logrus.Logger
}

func New(
	auth *service.AuthService,
	accounts *service.AccountService,
	cards *service.CardService,
	credits *service.CreditService,
	analytics *service.AnalyticsService,
	email *service.EmailService,
	log *logrus.Logger,
) *Handler {
	return &Handler{
		auth:      auth,
		accounts:  accounts,
		cards:     cards,
		credits:   credits,
		analytics: analytics,
		email:     email,
		log:       log,
	}
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// mapServiceError converts known service errors to HTTP status codes.
func mapServiceError(err error) int {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, service.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, service.ErrUserExists):
		return http.StatusConflict
	case errors.Is(err, service.ErrInvalidCredentials):
		return http.StatusUnauthorized
	case errors.Is(err, service.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusBadRequest
	}
}

// ---------- auth ----------

// Register godoc: POST /register
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	user, err := h.auth.Register(r.Context(), &req)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	// Send welcome email (non-blocking; failure is logged, not surfaced to client).
	go func() {
		if e := h.email.SendRegistrationWelcome(user.Email, user.Username); e != nil {
			h.log.WithError(e).Warn("welcome email failed")
		}
	}()
	writeJSON(w, http.StatusCreated, user)
}

// Login godoc: POST /login
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	token, expiresAt, err := h.auth.Login(r.Context(), &req)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.LoginResponse{Token: token, ExpiresAt: expiresAt})
}

// ---------- accounts ----------

// CreateAccount godoc: POST /accounts
func (h *Handler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	var req models.CreateAccountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	acc, err := h.accounts.CreateAccount(r.Context(), userID, &req)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, acc)
}

// GetUserAccounts godoc: GET /accounts
func (h *Handler) GetUserAccounts(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	list, err := h.accounts.ListUserAccounts(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// Deposit godoc: POST /accounts/{accountId}/deposit
func (h *Handler) Deposit(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	accountID := mux.Vars(r)["accountId"]

	var req models.DepositRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	acc, err := h.accounts.Deposit(r.Context(), userID, accountID, &req)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

// Withdraw godoc: POST /accounts/{accountId}/withdraw
func (h *Handler) Withdraw(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	accountID := mux.Vars(r)["accountId"]

	var req models.WithdrawRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	acc, err := h.accounts.Withdraw(r.Context(), userID, accountID, &req)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

// Transfer godoc: POST /transfer
func (h *Handler) Transfer(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	var req models.TransferRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := h.accounts.Transfer(r.Context(), userID, &req); err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---------- cards ----------

// IssueCard godoc: POST /cards
func (h *Handler) IssueCard(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	var req models.IssueCardRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	view, err := h.cards.IssueCard(r.Context(), userID, &req)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

// ListCards godoc: GET /accounts/{accountId}/cards
func (h *Handler) ListCards(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	accountID := mux.Vars(r)["accountId"]
	views, err := h.cards.ListCards(r.Context(), userID, accountID)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, views)
}

// PayWithCard godoc: POST /cards/pay
func (h *Handler) PayWithCard(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	var req models.PayWithCardRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := h.cards.PayWithCard(r.Context(), userID, &req); err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---------- credits ----------

// CreateCredit godoc: POST /credits
func (h *Handler) CreateCredit(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	var req models.CreateCreditRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	credit, err := h.credits.CreateCredit(r.Context(), userID, &req)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, credit)
}

// GetCreditSchedule godoc: GET /credits/{creditId}/schedule
func (h *Handler) GetCreditSchedule(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	creditID := mux.Vars(r)["creditId"]
	schedule, err := h.credits.GetSchedule(r.Context(), userID, creditID)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, schedule)
}

// ListCredits godoc: GET /credits
func (h *Handler) ListCredits(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	list, err := h.credits.ListUserCredits(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---------- analytics ----------

// GetAnalytics godoc: GET /analytics
func (h *Handler) GetAnalytics(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	result, err := h.analytics.GetAnalytics(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// PredictBalance godoc: GET /accounts/{accountId}/predict?days=30
func (h *Handler) PredictBalance(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	accountID := mux.Vars(r)["accountId"]

	daysStr := r.URL.Query().Get("days")
	days := 30
	if daysStr != "" {
		if d, err := strconv.Atoi(daysStr); err == nil {
			days = d
		}
	}

	forecast, err := h.analytics.PredictBalance(r.Context(), userID, accountID, days)
	if err != nil {
		writeError(w, mapServiceError(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, forecast)
}
