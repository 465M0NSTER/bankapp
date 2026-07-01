package service

import (
	"context"
	"fmt"
	"time"

	"bankapp/internal/models"
	"bankapp/internal/repository"

	"github.com/sirupsen/logrus"
)

// CardService implements card issuance, viewing and payments.
type CardService struct {
	cards      *repository.CardRepository
	accounts   *repository.AccountRepository
	txs        *repository.TransactionRepository
	hmacSecret []byte
	pgpKey     string
	log        *logrus.Logger
}

func NewCardService(cards *repository.CardRepository, accounts *repository.AccountRepository,
	txs *repository.TransactionRepository, hmacSecret []byte, pgpKey string, log *logrus.Logger) *CardService {
	return &CardService{cards: cards, accounts: accounts, txs: txs, hmacSecret: hmacSecret, pgpKey: pgpKey, log: log}
}

// IssueCard creates a new virtual card for an account owned by the user.
func (s *CardService) IssueCard(ctx context.Context, userID string, req *models.IssueCardRequest) (*models.CardView, error) {
	if req.AccountID == "" {
		return nil, fmt.Errorf("account_id is required")
	}
	acc, err := s.accounts.GetByID(ctx, req.AccountID)
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}
	if acc.UserID != userID {
		return nil, ErrForbidden
	}

	number, err := GenerateCardNumber()
	if err != nil {
		return nil, fmt.Errorf("generate card number: %w", err)
	}
	if !ValidateLuhn(number) {
		return nil, fmt.Errorf("generated card number failed luhn check")
	}
	expiry := time.Now().AddDate(4, 0, 0).Format("01/06")

	cvv, err := generateCVV()
	if err != nil {
		return nil, fmt.Errorf("generate cvv: %w", err)
	}
	cvvHash, err := HashCVV(cvv)
	if err != nil {
		return nil, fmt.Errorf("hash cvv: %w", err)
	}
	sign := ComputeHMAC(number, s.hmacSecret)

	id, err := s.cards.CreateEncrypted(ctx, req.AccountID, number, expiry, cvvHash, sign, s.pgpKey)
	if err != nil {
		return nil, fmt.Errorf("store card: %w", err)
	}

	s.log.WithFields(logrus.Fields{"card_id": id, "account_id": req.AccountID}).Info("card issued")

	return &models.CardView{
		ID:        id,
		AccountID: req.AccountID,
		Number:    number, // returned once at issuance; subsequent views are masked
		Expiry:    expiry,
		CreatedAt: time.Now(),
	}, nil
}

// ListCards returns masked card views for all cards on an account the user owns.
func (s *CardService) ListCards(ctx context.Context, userID, accountID string) ([]*models.CardView, error) {
	acc, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}
	if acc.UserID != userID {
		return nil, ErrForbidden
	}

	cards, err := s.cards.ListByAccount(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}

	var views []*models.CardView
	for _, c := range cards {
		_, number, expiry, err := s.cards.GetDecrypted(ctx, c.ID, s.pgpKey)
		if err != nil {
			return nil, fmt.Errorf("decrypt card %s: %w", c.ID, err)
		}
		if !VerifyHMAC(number, c.HMACSign, s.hmacSecret) {
			s.log.WithField("card_id", c.ID).Warn("card data integrity check failed")
			continue
		}
		views = append(views, &models.CardView{
			ID:        c.ID,
			AccountID: c.AccountID,
			Number:    models.MaskNumber(number),
			Expiry:    expiry,
			CreatedAt: c.CreatedAt,
		})
	}
	return views, nil
}

// PayWithCard performs a payment using the card balance (debits the linked account).
func (s *CardService) PayWithCard(ctx context.Context, userID string, req *models.PayWithCardRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}

	card, number, _, err := s.cards.GetDecrypted(ctx, req.CardID, s.pgpKey)
	if err != nil {
		return fmt.Errorf("get card: %w", err)
	}
	if !VerifyHMAC(number, card.HMACSign, s.hmacSecret) {
		return fmt.Errorf("card data integrity check failed")
	}

	acc, err := s.accounts.GetByID(ctx, card.AccountID)
	if err != nil {
		return fmt.Errorf("get account: %w", err)
	}
	if acc.UserID != userID {
		return ErrForbidden
	}

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	locked, err := s.accounts.GetByIDForUpdate(ctx, tx, acc.ID)
	if err != nil {
		return fmt.Errorf("lock account: %w", err)
	}
	if locked.Balance < req.Amount {
		return ErrInsufficientFunds
	}

	if err := s.accounts.UpdateBalanceTx(ctx, tx, acc.ID, -req.Amount); err != nil {
		return fmt.Errorf("debit account: %w", err)
	}
	if _, err := s.txs.CreateTx(ctx, tx, &models.Transaction{
		FromAccountID: &acc.ID,
		Amount:        req.Amount,
		Type:          models.TxTypeCardPayment,
		Description:   req.Description,
	}); err != nil {
		return fmt.Errorf("record transaction: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func generateCVV() (string, error) {
	num, err := GenerateCardNumber() // reuse randomness source, take 3 digits
	if err != nil {
		return "", err
	}
	return num[len(num)-3:], nil
}
