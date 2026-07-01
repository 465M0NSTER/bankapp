package repository

import (
	"context"
	"database/sql"
	"fmt"

	"bankapp/internal/models"
)

// CardRepository encapsulates SQL access to the cards table.
// Card numbers/expiry are stored already-encrypted (PGP, by service layer
// or via pgcrypto), CVV is stored bcrypt-hashed.
type CardRepository struct {
	db *sql.DB
}

func NewCardRepository(db *sql.DB) *CardRepository {
	return &CardRepository{db: db}
}

// CreateEncrypted inserts a card, encrypting number/expiry with PostgreSQL's
// pgcrypto pgp_sym_encrypt using the supplied symmetric key (PGP_KEY).
func (r *CardRepository) CreateEncrypted(ctx context.Context, accountID, number, expiry, cvvHash, hmacSign, pgpKey string) (string, error) {
	query := `INSERT INTO cards (account_id, number_enc, expiry_enc, cvv_hash, hmac_sign)
	          VALUES ($1, pgp_sym_encrypt($2, $5), pgp_sym_encrypt($3, $5), $4, $6)
	          RETURNING id`
	var id string
	if err := r.db.QueryRowContext(ctx, query, accountID, number, expiry, cvvHash, pgpKey, hmacSign).Scan(&id); err != nil {
		return "", fmt.Errorf("insert encrypted card: %w", err)
	}
	return id, nil
}

// GetDecrypted fetches a card and decrypts number/expiry server-side using pgcrypto.
func (r *CardRepository) GetDecrypted(ctx context.Context, id, pgpKey string) (*models.Card, string, string, error) {
	query := `SELECT id, account_id, pgp_sym_decrypt(number_enc::bytea, $2),
	                 pgp_sym_decrypt(expiry_enc::bytea, $2), cvv_hash, hmac_sign, created_at
	          FROM cards WHERE id = $1`
	c := &models.Card{}
	var number, expiry string
	err := r.db.QueryRowContext(ctx, query, id, pgpKey).
		Scan(&c.ID, &c.AccountID, &number, &expiry, &c.CVVHash, &c.HMACSign, &c.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, "", "", ErrNotFound
	}
	if err != nil {
		return nil, "", "", fmt.Errorf("get decrypted card: %w", err)
	}
	return c, number, expiry, nil
}

func (r *CardRepository) Create(ctx context.Context, c *models.Card) (string, error) {
	query := `INSERT INTO cards (account_id, number_enc, expiry_enc, cvv_hash, hmac_sign)
	          VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`
	var id string
	if err := r.db.QueryRowContext(ctx, query, c.AccountID, c.NumberEnc, c.ExpiryEnc, c.CVVHash, c.HMACSign).
		Scan(&id, &c.CreatedAt); err != nil {
		return "", fmt.Errorf("insert card: %w", err)
	}
	return id, nil
}

func (r *CardRepository) GetByID(ctx context.Context, id string) (*models.Card, error) {
	query := `SELECT id, account_id, number_enc, expiry_enc, cvv_hash, hmac_sign, created_at
	          FROM cards WHERE id = $1`
	c := &models.Card{}
	err := r.db.QueryRowContext(ctx, query, id).
		Scan(&c.ID, &c.AccountID, &c.NumberEnc, &c.ExpiryEnc, &c.CVVHash, &c.HMACSign, &c.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get card by id: %w", err)
	}
	return c, nil
}

func (r *CardRepository) ListByAccount(ctx context.Context, accountID string) ([]*models.Card, error) {
	query := `SELECT id, account_id, number_enc, expiry_enc, cvv_hash, hmac_sign, created_at
	          FROM cards WHERE account_id = $1 ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}
	defer rows.Close()

	var result []*models.Card
	for rows.Next() {
		c := &models.Card{}
		if err := rows.Scan(&c.ID, &c.AccountID, &c.NumberEnc, &c.ExpiryEnc, &c.CVVHash, &c.HMACSign, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan card: %w", err)
		}
		result = append(result, c)
	}
	return result, rows.Err()
}
