package service

import (
	"context"
	"errors"
	"fmt"

	"bankapp/internal/models"
	"bankapp/internal/repository"

	"github.com/sirupsen/logrus"
)

var (
	ErrForbidden        = errors.New("access to this resource is forbidden")
	ErrInsufficientFunds = errors.New("insufficient funds")
)

// AccountService implements account & transfer business logic.
type AccountService struct {
	accounts *repository.AccountRepository
	txs      *repository.TransactionRepository
	log      *logrus.Logger
}

func NewAccountService(accounts *repository.AccountRepository, txs *repository.TransactionRepository, log *logrus.Logger) *AccountService {
	return &AccountService{accounts: accounts, txs: txs, log: log}
}

func (s *AccountService) CreateAccount(ctx context.Context, userID string, req *models.CreateAccountRequest) (*models.Account, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	a := &models.Account{UserID: userID, Currency: req.Currency, Balance: 0}
	id, err := s.accounts.Create(ctx, a)
	if err != nil {
		return nil, fmt.Errorf("create account: %w", err)
	}
	a.ID = id
	return a, nil
}

func (s *AccountService) ListUserAccounts(ctx context.Context, userID string) ([]*models.Account, error) {
	return s.accounts.ListByUser(ctx, userID)
}

// authorizeOwner ensures the account belongs to the requesting user.
func (s *AccountService) authorizeOwner(ctx context.Context, accountID, userID string) (*models.Account, error) {
	a, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if a.UserID != userID {
		return nil, ErrForbidden
	}
	return a, nil
}

// Deposit adds funds to an account the user owns.
func (s *AccountService) Deposit(ctx context.Context, userID, accountID string, req *models.DepositRequest) (*models.Account, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if _, err := s.authorizeOwner(ctx, accountID, userID); err != nil {
		return nil, err
	}

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.accounts.UpdateBalanceTx(ctx, tx, accountID, req.Amount); err != nil {
		return nil, fmt.Errorf("update balance: %w", err)
	}
	toID := accountID
	if _, err := s.txs.CreateTx(ctx, tx, &models.Transaction{ToAccountID: &toID, Amount: req.Amount, Type: models.TxTypeDeposit, Description: "deposit"}); err != nil {
		return nil, fmt.Errorf("record transaction: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return s.accounts.GetByID(ctx, accountID)
}

// Withdraw deducts funds from an account the user owns, checking sufficiency.
func (s *AccountService) Withdraw(ctx context.Context, userID, accountID string, req *models.WithdrawRequest) (*models.Account, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if _, err := s.authorizeOwner(ctx, accountID, userID); err != nil {
		return nil, err
	}

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	acc, err := s.accounts.GetByIDForUpdate(ctx, tx, accountID)
	if err != nil {
		return nil, fmt.Errorf("lock account: %w", err)
	}
	if acc.Balance < req.Amount {
		return nil, ErrInsufficientFunds
	}

	if err := s.accounts.UpdateBalanceTx(ctx, tx, accountID, -req.Amount); err != nil {
		return nil, fmt.Errorf("update balance: %w", err)
	}
	fromID := accountID
	if _, err := s.txs.CreateTx(ctx, tx, &models.Transaction{FromAccountID: &fromID, Amount: req.Amount, Type: models.TxTypeWithdraw, Description: "withdraw"}); err != nil {
		return nil, fmt.Errorf("record transaction: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return s.accounts.GetByID(ctx, accountID)
}

// Transfer moves funds between two accounts atomically. The source account
// must belong to the requesting user; the destination may belong to anyone.
func (s *AccountService) Transfer(ctx context.Context, userID string, req *models.TransferRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}

	from, err := s.accounts.GetByID(ctx, req.FromAccountID)
	if err != nil {
		return fmt.Errorf("get source account: %w", err)
	}
	if from.UserID != userID {
		return ErrForbidden
	}
	if _, err := s.accounts.GetByID(ctx, req.ToAccountID); err != nil {
		return fmt.Errorf("get destination account: %w", err)
	}

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Lock accounts in a deterministic order to avoid deadlocks.
	first, second := req.FromAccountID, req.ToAccountID
	if first > second {
		first, second = second, first
	}
	if _, err := s.accounts.GetByIDForUpdate(ctx, tx, first); err != nil {
		return fmt.Errorf("lock account: %w", err)
	}
	if _, err := s.accounts.GetByIDForUpdate(ctx, tx, second); err != nil {
		return fmt.Errorf("lock account: %w", err)
	}

	srcAcc, err := s.accounts.GetByIDForUpdate(ctx, tx, req.FromAccountID)
	if err != nil {
		return fmt.Errorf("recheck source: %w", err)
	}
	if srcAcc.Balance < req.Amount {
		return ErrInsufficientFunds
	}

	if err := s.accounts.UpdateBalanceTx(ctx, tx, req.FromAccountID, -req.Amount); err != nil {
		return fmt.Errorf("debit source: %w", err)
	}
	if err := s.accounts.UpdateBalanceTx(ctx, tx, req.ToAccountID, req.Amount); err != nil {
		return fmt.Errorf("credit destination: %w", err)
	}
	if _, err := s.txs.CreateTx(ctx, tx, &models.Transaction{
		FromAccountID: &req.FromAccountID,
		ToAccountID:   &req.ToAccountID,
		Amount:        req.Amount,
		Type:          models.TxTypeTransfer,
		Description:   "transfer",
	}); err != nil {
		return fmt.Errorf("record transaction: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	s.log.WithFields(logrus.Fields{"from": req.FromAccountID, "to": req.ToAccountID, "amount": req.Amount}).Info("transfer completed")
	return nil
}
