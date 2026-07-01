package repository

import (
	"context"
	"database/sql"
	"fmt"

	"bankapp/internal/models"
)

// AccountRepository encapsulates SQL access to the accounts table.
type AccountRepository struct {
	db *sql.DB
}

func NewAccountRepository(db *sql.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

func (r *AccountRepository) Create(ctx context.Context, a *models.Account) (string, error) {
	query := `INSERT INTO accounts (user_id, currency, balance, is_credit)
	          VALUES ($1, $2, $3, $4) RETURNING id, created_at, updated_at`
	var id string
	if err := r.db.QueryRowContext(ctx, query, a.UserID, a.Currency, a.Balance, a.IsCredit).
		Scan(&id, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return "", fmt.Errorf("insert account: %w", err)
	}
	return id, nil
}

func (r *AccountRepository) GetByID(ctx context.Context, id string) (*models.Account, error) {
	query := `SELECT id, user_id, currency, balance, is_credit, created_at, updated_at
	          FROM accounts WHERE id = $1`
	a := &models.Account{}
	err := r.db.QueryRowContext(ctx, query, id).
		Scan(&a.ID, &a.UserID, &a.Currency, &a.Balance, &a.IsCredit, &a.CreatedAt, &a.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get account by id: %w", err)
	}
	return a, nil
}

// GetByIDForUpdate locks the account row inside an existing transaction.
func (r *AccountRepository) GetByIDForUpdate(ctx context.Context, tx *sql.Tx, id string) (*models.Account, error) {
	query := `SELECT id, user_id, currency, balance, is_credit, created_at, updated_at
	          FROM accounts WHERE id = $1 FOR UPDATE`
	a := &models.Account{}
	err := tx.QueryRowContext(ctx, query, id).
		Scan(&a.ID, &a.UserID, &a.Currency, &a.Balance, &a.IsCredit, &a.CreatedAt, &a.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get account for update: %w", err)
	}
	return a, nil
}

func (r *AccountRepository) ListByUser(ctx context.Context, userID string) ([]*models.Account, error) {
	query := `SELECT id, user_id, currency, balance, is_credit, created_at, updated_at
	          FROM accounts WHERE user_id = $1 ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	var result []*models.Account
	for rows.Next() {
		a := &models.Account{}
		if err := rows.Scan(&a.ID, &a.UserID, &a.Currency, &a.Balance, &a.IsCredit, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan account: %w", err)
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

// UpdateBalanceTx adjusts the balance of an account within a transaction (delta can be negative).
func (r *AccountRepository) UpdateBalanceTx(ctx context.Context, tx *sql.Tx, accountID string, delta float64) error {
	query := `UPDATE accounts SET balance = balance + $1, updated_at = now() WHERE id = $2`
	res, err := tx.ExecContext(ctx, query, delta, accountID)
	if err != nil {
		return fmt.Errorf("update balance: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// BeginTx exposes transaction creation for service-layer orchestration.
func (r *AccountRepository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.BeginTx(ctx, nil)
}
