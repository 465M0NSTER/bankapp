package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"bankapp/internal/models"
)

// TransactionRepository encapsulates SQL access to the transactions table.
type TransactionRepository struct {
	db *sql.DB
}

func NewTransactionRepository(db *sql.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

// CreateTx inserts a transaction row within an existing DB transaction.
func (r *TransactionRepository) CreateTx(ctx context.Context, tx *sql.Tx, t *models.Transaction) (string, error) {
	query := `INSERT INTO transactions (from_account_id, to_account_id, amount, type, description)
	          VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`
	var id string
	if err := tx.QueryRowContext(ctx, query, t.FromAccountID, t.ToAccountID, t.Amount, t.Type, t.Description).
		Scan(&id, &t.CreatedAt); err != nil {
		return "", fmt.Errorf("insert transaction: %w", err)
	}
	return id, nil
}

// Create inserts a transaction row outside of any explicit transaction.
func (r *TransactionRepository) Create(ctx context.Context, t *models.Transaction) (string, error) {
	query := `INSERT INTO transactions (from_account_id, to_account_id, amount, type, description)
	          VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`
	var id string
	if err := r.db.QueryRowContext(ctx, query, t.FromAccountID, t.ToAccountID, t.Amount, t.Type, t.Description).
		Scan(&id, &t.CreatedAt); err != nil {
		return "", fmt.Errorf("insert transaction: %w", err)
	}
	return id, nil
}

// ListByAccountSince returns all transactions touching the account since a given time.
func (r *TransactionRepository) ListByAccountSince(ctx context.Context, accountID string, since time.Time) ([]*models.Transaction, error) {
	query := `SELECT id, from_account_id, to_account_id, amount, type, description, created_at
	          FROM transactions
	          WHERE (from_account_id = $1 OR to_account_id = $1) AND created_at >= $2
	          ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, accountID, since)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	var result []*models.Transaction
	for rows.Next() {
		t := &models.Transaction{}
		if err := rows.Scan(&t.ID, &t.FromAccountID, &t.ToAccountID, &t.Amount, &t.Type, &t.Description, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

// SumByTypeSince aggregates income/expense for an account in a given period.
// "income" = sum of amounts where account is the receiver, "expense" = where it's the sender.
func (r *TransactionRepository) SumByTypeSince(ctx context.Context, accountID string, since time.Time) (income float64, expense float64, err error) {
	queryIncome := `SELECT COALESCE(SUM(amount), 0) FROM transactions WHERE to_account_id = $1 AND created_at >= $2`
	queryExpense := `SELECT COALESCE(SUM(amount), 0) FROM transactions WHERE from_account_id = $1 AND created_at >= $2`

	if err = r.db.QueryRowContext(ctx, queryIncome, accountID, since).Scan(&income); err != nil {
		return 0, 0, fmt.Errorf("sum income: %w", err)
	}
	if err = r.db.QueryRowContext(ctx, queryExpense, accountID, since).Scan(&expense); err != nil {
		return 0, 0, fmt.Errorf("sum expense: %w", err)
	}
	return income, expense, nil
}


