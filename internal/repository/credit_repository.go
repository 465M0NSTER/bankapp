package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"bankapp/internal/models"
)

// CreditRepository encapsulates SQL access to credits and payment_schedules.
type CreditRepository struct {
	db *sql.DB
}

func NewCreditRepository(db *sql.DB) *CreditRepository {
	return &CreditRepository{db: db}
}

func (r *CreditRepository) Create(ctx context.Context, c *models.Credit) (string, error) {
	query := `INSERT INTO credits (user_id, account_id, principal, interest_rate, term_months, monthly_payment, status)
	          VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at`
	var id string
	if err := r.db.QueryRowContext(ctx, query, c.UserID, c.AccountID, c.Principal, c.InterestRate,
		c.TermMonths, c.MonthlyPayment, c.Status).Scan(&id, &c.CreatedAt); err != nil {
		return "", fmt.Errorf("insert credit: %w", err)
	}
	return id, nil
}

func (r *CreditRepository) GetByID(ctx context.Context, id string) (*models.Credit, error) {
	query := `SELECT id, user_id, account_id, principal, interest_rate, term_months, monthly_payment, status, created_at
	          FROM credits WHERE id = $1`
	c := &models.Credit{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(&c.ID, &c.UserID, &c.AccountID, &c.Principal,
		&c.InterestRate, &c.TermMonths, &c.MonthlyPayment, &c.Status, &c.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get credit: %w", err)
	}
	return c, nil
}

func (r *CreditRepository) ListByUser(ctx context.Context, userID string) ([]*models.Credit, error) {
	query := `SELECT id, user_id, account_id, principal, interest_rate, term_months, monthly_payment, status, created_at
	          FROM credits WHERE user_id = $1 ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list credits: %w", err)
	}
	defer rows.Close()
	var result []*models.Credit
	for rows.Next() {
		c := &models.Credit{}
		if err := rows.Scan(&c.ID, &c.UserID, &c.AccountID, &c.Principal, &c.InterestRate,
			&c.TermMonths, &c.MonthlyPayment, &c.Status, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan credit: %w", err)
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (r *CreditRepository) CreateSchedule(ctx context.Context, s *models.PaymentSchedule) (string, error) {
	query := `INSERT INTO payment_schedules (credit_id, period_number, due_date, amount, principal_part, interest_part, paid, penalty)
	          VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`
	var id string
	if err := r.db.QueryRowContext(ctx, query, s.CreditID, s.PeriodNumber, s.DueDate, s.Amount,
		s.PrincipalPart, s.InterestPart, s.Paid, s.Penalty).Scan(&id); err != nil {
		return "", fmt.Errorf("insert schedule: %w", err)
	}
	return id, nil
}

func (r *CreditRepository) ListScheduleByCredit(ctx context.Context, creditID string) ([]*models.PaymentSchedule, error) {
	query := `SELECT id, credit_id, period_number, due_date, amount, principal_part, interest_part, paid, paid_at, penalty
	          FROM payment_schedules WHERE credit_id = $1 ORDER BY period_number ASC`
	rows, err := r.db.QueryContext(ctx, query, creditID)
	if err != nil {
		return nil, fmt.Errorf("list schedule: %w", err)
	}
	defer rows.Close()
	var result []*models.PaymentSchedule
	for rows.Next() {
		s := &models.PaymentSchedule{}
		if err := rows.Scan(&s.ID, &s.CreditID, &s.PeriodNumber, &s.DueDate, &s.Amount,
			&s.PrincipalPart, &s.InterestPart, &s.Paid, &s.PaidAt, &s.Penalty); err != nil {
			return nil, fmt.Errorf("scan schedule: %w", err)
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

// ListUnpaidDueBefore returns all unpaid installments due on/before the given date,
// across all active credits — used by the scheduler.
func (r *CreditRepository) ListUnpaidDueBefore(ctx context.Context, before time.Time) ([]*models.PaymentSchedule, error) {
	query := `SELECT id, credit_id, period_number, due_date, amount, principal_part, interest_part, paid, paid_at, penalty
	          FROM payment_schedules WHERE paid = false AND due_date <= $1 ORDER BY due_date ASC`
	rows, err := r.db.QueryContext(ctx, query, before)
	if err != nil {
		return nil, fmt.Errorf("list unpaid schedules: %w", err)
	}
	defer rows.Close()
	var result []*models.PaymentSchedule
	for rows.Next() {
		s := &models.PaymentSchedule{}
		if err := rows.Scan(&s.ID, &s.CreditID, &s.PeriodNumber, &s.DueDate, &s.Amount,
			&s.PrincipalPart, &s.InterestPart, &s.Paid, &s.PaidAt, &s.Penalty); err != nil {
			return nil, fmt.Errorf("scan schedule: %w", err)
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

// MarkPaidTx flags an installment as paid within a DB transaction.
func (r *CreditRepository) MarkPaidTx(ctx context.Context, tx *sql.Tx, scheduleID string) error {
	query := `UPDATE payment_schedules SET paid = true, paid_at = now() WHERE id = $1`
	_, err := tx.ExecContext(ctx, query, scheduleID)
	if err != nil {
		return fmt.Errorf("mark schedule paid: %w", err)
	}
	return nil
}

// ApplyPenaltyTx increases the penalty and pushes amount due by +10%.
func (r *CreditRepository) ApplyPenaltyTx(ctx context.Context, tx *sql.Tx, scheduleID string, penalty float64) error {
	query := `UPDATE payment_schedules SET penalty = penalty + $1 WHERE id = $2`
	_, err := tx.ExecContext(ctx, query, penalty, scheduleID)
	if err != nil {
		return fmt.Errorf("apply penalty: %w", err)
	}
	return nil
}

func (r *CreditRepository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.BeginTx(ctx, nil)
}
