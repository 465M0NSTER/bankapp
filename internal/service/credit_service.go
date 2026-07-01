package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"bankapp/internal/models"
	"bankapp/internal/repository"

	"github.com/sirupsen/logrus"
)

// CreditService handles credit creation, annuity math and schedule generation.
type CreditService struct {
	credits  *repository.CreditRepository
	accounts *repository.AccountRepository
	txs      *repository.TransactionRepository
	cbr      *CBRService
	log      *logrus.Logger
}

func NewCreditService(
	credits *repository.CreditRepository,
	accounts *repository.AccountRepository,
	txs *repository.TransactionRepository,
	cbr *CBRService,
	log *logrus.Logger,
) *CreditService {
	return &CreditService{credits: credits, accounts: accounts, txs: txs, cbr: cbr, log: log}
}

// CreateCredit opens a new credit: fetches CBR rate, calculates annuity,
// disburses principal and generates the payment schedule.
func (s *CreditService) CreateCredit(ctx context.Context, userID string, req *models.CreateCreditRequest) (*models.Credit, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	acc, err := s.accounts.GetByID(ctx, req.AccountID)
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}
	if acc.UserID != userID {
		return nil, ErrForbidden
	}

	rate, err := s.cbr.GetRate()
	if err != nil {
		s.log.WithError(err).Warn("CBR unavailable, using fallback rate 21%")
		rate = 21.0
	}

	monthly := CalcAnnuityPayment(req.Principal, rate, req.TermMonths)

	credit := &models.Credit{
		UserID:         userID,
		AccountID:      req.AccountID,
		Principal:      req.Principal,
		InterestRate:   rate,
		TermMonths:     req.TermMonths,
		MonthlyPayment: monthly,
		Status:         "active",
	}
	id, err := s.credits.Create(ctx, credit)
	if err != nil {
		return nil, fmt.Errorf("create credit: %w", err)
	}
	credit.ID = id

	// Deposit principal into the linked account.
	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.accounts.UpdateBalanceTx(ctx, tx, req.AccountID, req.Principal); err != nil {
		return nil, fmt.Errorf("credit account: %w", err)
	}
	toID := req.AccountID
	if _, err := s.txs.CreateTx(ctx, tx, &models.Transaction{
		ToAccountID: &toID,
		Amount:      req.Principal,
		Type:        models.TxTypeCreditPayment,
		Description: "credit disbursement " + id,
	}); err != nil {
		return nil, fmt.Errorf("record disbursement: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	if err := s.buildSchedule(ctx, credit); err != nil {
		return nil, fmt.Errorf("build schedule: %w", err)
	}

	s.log.WithFields(logrus.Fields{"credit_id": id, "principal": req.Principal, "rate": rate}).Info("credit created")
	return credit, nil
}

// GetSchedule returns the payment schedule for a credit owned by the user.
func (s *CreditService) GetSchedule(ctx context.Context, userID, creditID string) ([]*models.PaymentSchedule, error) {
	credit, err := s.credits.GetByID(ctx, creditID)
	if err != nil {
		return nil, err
	}
	if credit.UserID != userID {
		return nil, ErrForbidden
	}
	return s.credits.ListScheduleByCredit(ctx, creditID)
}

// ListUserCredits returns all credits belonging to the user.
func (s *CreditService) ListUserCredits(ctx context.Context, userID string) ([]*models.Credit, error) {
	return s.credits.ListByUser(ctx, userID)
}

// buildSchedule generates all payment_schedule rows.
func (s *CreditService) buildSchedule(ctx context.Context, c *models.Credit) error {
	monthlyRate := c.InterestRate / 100.0 / 12.0
	remaining := c.Principal

	for i := 1; i <= c.TermMonths; i++ {
		interestPart := remaining * monthlyRate
		principalPart := c.MonthlyPayment - interestPart
		if i == c.TermMonths {
			principalPart = remaining // absorb rounding
		}
		remaining -= principalPart

		row := &models.PaymentSchedule{
			CreditID:      c.ID,
			PeriodNumber:  i,
			DueDate:       c.CreatedAt.AddDate(0, i, 0),
			Amount:        Round2(interestPart + principalPart),
			PrincipalPart: Round2(principalPart),
			InterestPart:  Round2(interestPart),
			Paid:          false,
			Penalty:       0,
		}
		if _, err := s.credits.CreateSchedule(ctx, row); err != nil {
			return fmt.Errorf("save period %d: %w", i, err)
		}
	}
	return nil
}

// CalcAnnuityPayment computes the fixed monthly annuity payment.
func CalcAnnuityPayment(principal, annualRate float64, months int) float64 {
	if annualRate == 0 {
		return Round2(principal / float64(months))
	}
	r := annualRate / 100.0 / 12.0
	n := float64(months)
	factor := math.Pow(1+r, n)
	payment := principal * r * factor / (factor - 1)
	return Round2(payment)
}

// Round2 rounds a float to 2 decimal places.
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// ProcessOverduePayment tries to debit the linked account for the due amount.
// If balance is insufficient it applies a 10% penalty.
func (s *CreditService) ProcessOverduePayment(ctx context.Context, schedule *models.PaymentSchedule) (penaltyApplied bool, err error) {
	credit, err := s.credits.GetByID(ctx, schedule.CreditID)
	if err != nil {
		return false, fmt.Errorf("get credit: %w", err)
	}

	acc, err := s.accounts.GetByID(ctx, credit.AccountID)
	if err != nil {
		return false, fmt.Errorf("get account: %w", err)
	}

	totalDue := schedule.Amount + schedule.Penalty

	dbTx, err := s.credits.BeginTx(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer dbTx.Rollback()

	locked, err := s.accounts.GetByIDForUpdate(ctx, dbTx, acc.ID)
	if err != nil {
		return false, fmt.Errorf("lock account: %w", err)
	}

	if locked.Balance < totalDue {
		penalty := Round2(schedule.Amount * 0.10)
		if err := s.credits.ApplyPenaltyTx(ctx, dbTx, schedule.ID, penalty); err != nil {
			return false, fmt.Errorf("apply penalty: %w", err)
		}
		if err := dbTx.Commit(); err != nil {
			return false, fmt.Errorf("commit penalty: %w", err)
		}
		s.log.WithFields(logrus.Fields{"schedule_id": schedule.ID, "penalty": penalty}).Warn("payment overdue — penalty applied")
		return true, nil
	}

	if err := s.accounts.UpdateBalanceTx(ctx, dbTx, acc.ID, -totalDue); err != nil {
		return false, fmt.Errorf("debit account: %w", err)
	}
	if err := s.credits.MarkPaidTx(ctx, dbTx, schedule.ID); err != nil {
		return false, fmt.Errorf("mark paid: %w", err)
	}
	fromID := acc.ID
	if _, err := s.txs.CreateTx(ctx, dbTx, &models.Transaction{
		FromAccountID: &fromID,
		Amount:        totalDue,
		Type:          models.TxTypeCreditPayment,
		Description:   fmt.Sprintf("auto credit payment period %d", schedule.PeriodNumber),
	}); err != nil {
		return false, fmt.Errorf("record tx: %w", err)
	}
	if err := dbTx.Commit(); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	s.log.WithField("schedule_id", schedule.ID).Info("credit payment processed")
	return false, nil
}

// GetUnpaidDueBefore is used by the scheduler.
func (s *CreditService) GetUnpaidDueBefore(ctx context.Context, t time.Time) ([]*models.PaymentSchedule, error) {
	return s.credits.ListUnpaidDueBefore(ctx, t)
}
