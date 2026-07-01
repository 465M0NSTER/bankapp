package service

import (
	"context"
	"fmt"
	"time"

	"bankapp/internal/models"
	"bankapp/internal/repository"
)

// AnalyticsService provides financial analytics for a user account.
type AnalyticsService struct {
	accounts *repository.AccountRepository
	txs      *repository.TransactionRepository
	credits  *repository.CreditRepository
}

func NewAnalyticsService(
	accounts *repository.AccountRepository,
	txs *repository.TransactionRepository,
	credits *repository.CreditRepository,
) *AnalyticsService {
	return &AnalyticsService{accounts: accounts, txs: txs, credits: credits}
}

// MonthlySummary holds income/expense totals for the current month.
type MonthlySummary struct {
	AccountID string  `json:"account_id"`
	Period    string  `json:"period"` // "YYYY-MM"
	Income    float64 `json:"income"`
	Expense   float64 `json:"expense"`
	Net       float64 `json:"net"`
}

// CreditLoad describes the current credit burden.
type CreditLoad struct {
	TotalCredits   int     `json:"total_credits"`
	TotalRemaining float64 `json:"total_remaining_debt"`
	MonthlyPayment float64 `json:"total_monthly_payment"`
}

// AnalyticsResponse is the full analytics payload.
type AnalyticsResponse struct {
	MonthlySummaries []MonthlySummary `json:"monthly_summaries"`
	CreditLoad       CreditLoad       `json:"credit_load"`
}

// BalanceForecast is the response for the balance prediction endpoint.
type BalanceForecast struct {
	AccountID     string         `json:"account_id"`
	CurrentBalance float64       `json:"current_balance"`
	Days          int            `json:"days"`
	ForecastAt    time.Time      `json:"forecast_at"`
	ForecastBalance float64      `json:"forecast_balance"`
	PlannedPayments []PlannedPayment `json:"planned_payments"`
}

// PlannedPayment is a single upcoming credit payment within the forecast window.
type PlannedPayment struct {
	CreditID string    `json:"credit_id"`
	DueDate  time.Time `json:"due_date"`
	Amount   float64   `json:"amount"`
}

// GetAnalytics returns monthly stats and credit load for a user.
func (s *AnalyticsService) GetAnalytics(ctx context.Context, userID string) (*AnalyticsResponse, error) {
	accounts, err := s.accounts.ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}

	now := time.Now()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	var summaries []MonthlySummary
	for _, acc := range accounts {
		income, expense, err := s.txs.SumByTypeSince(ctx, acc.ID, startOfMonth)
		if err != nil {
			return nil, fmt.Errorf("sum transactions for account %s: %w", acc.ID, err)
		}
		summaries = append(summaries, MonthlySummary{
			AccountID: acc.ID,
			Period:    now.Format("2006-01"),
			Income:    income,
			Expense:   expense,
			Net:       income - expense,
		})
	}

	credits, err := s.credits.ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list credits: %w", err)
	}

	load := CreditLoad{}
	for _, c := range credits {
		if c.Status != "active" {
			continue
		}
		load.TotalCredits++
		load.MonthlyPayment += c.MonthlyPayment
		// Sum unpaid installments as remaining debt.
		schedules, err := s.credits.ListScheduleByCredit(ctx, c.ID)
		if err != nil {
			return nil, fmt.Errorf("list schedule: %w", err)
		}
		for _, sch := range schedules {
			if !sch.Paid {
				load.TotalRemaining += sch.Amount + sch.Penalty
			}
		}
	}

	return &AnalyticsResponse{
		MonthlySummaries: summaries,
		CreditLoad:       load,
	}, nil
}

// PredictBalance forecasts the balance for an account N days into the future
// by subtracting upcoming credit payments. Max 365 days.
func (s *AnalyticsService) PredictBalance(ctx context.Context, userID, accountID string, days int) (*BalanceForecast, error) {
	if days <= 0 || days > 365 {
		return nil, fmt.Errorf("days must be between 1 and 365")
	}

	acc, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if acc.UserID != userID {
		return nil, ErrForbidden
	}

	horizon := time.Now().AddDate(0, 0, days)
	credits, err := s.credits.ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list credits: %w", err)
	}

	forecast := acc.Balance
	var planned []PlannedPayment

	for _, c := range credits {
		if c.Status != "active" || c.AccountID != accountID {
			continue
		}
		schedules, err := s.credits.ListScheduleByCredit(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		for _, sch := range schedules {
			if !sch.Paid && !sch.DueDate.After(horizon) {
				forecast -= sch.Amount + sch.Penalty
				planned = append(planned, PlannedPayment{
					CreditID: c.ID,
					DueDate:  sch.DueDate,
					Amount:   sch.Amount + sch.Penalty,
				})
			}
		}
	}

	return &BalanceForecast{
		AccountID:       accountID,
		CurrentBalance:  acc.Balance,
		Days:            days,
		ForecastAt:      horizon,
		ForecastBalance: Round2(forecast),
		PlannedPayments: planned,
	}, nil
}

// GetUserAccountsAnalytics is a helper to check ownership before GetAnalytics call.
func (s *AnalyticsService) CheckAccountOwner(ctx context.Context, userID, accountID string) error {
	acc, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return err
	}
	if acc.UserID != userID {
		return ErrForbidden
	}
	return nil
}

// GetMonthlyTransactions returns all transactions for the account in the current month.
func (s *AnalyticsService) GetMonthlyTransactions(ctx context.Context, userID, accountID string) ([]*models.Transaction, error) {
	if err := s.CheckAccountOwner(ctx, userID, accountID); err != nil {
		return nil, err
	}
	now := time.Now()
	since := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return s.txs.ListByAccountSince(ctx, accountID, since)
}
