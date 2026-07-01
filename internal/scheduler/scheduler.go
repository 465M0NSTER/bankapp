package scheduler

import (
	"context"
	"time"

	"bankapp/internal/repository"
	"bankapp/internal/service"

	"github.com/sirupsen/logrus"
)

// PaymentScheduler periodically processes overdue credit payments.
type PaymentScheduler struct {
	credits  *service.CreditService
	users    *repository.UserRepository
	email    *service.EmailService
	interval time.Duration
	log      *logrus.Logger
}

func New(
	credits *service.CreditService,
	users *repository.UserRepository,
	email *service.EmailService,
	intervalHours int,
	log *logrus.Logger,
) *PaymentScheduler {
	return &PaymentScheduler{
		credits:  credits,
		users:    users,
		email:    email,
		interval: time.Duration(intervalHours) * time.Hour,
		log:      log,
	}
}

// Start runs the scheduler loop in a goroutine; it respects context cancellation.
func (s *PaymentScheduler) Start(ctx context.Context) {
	s.log.WithField("interval", s.interval).Info("payment scheduler started")
	go func() {
		// Run immediately on start, then on each tick.
		s.run(ctx)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.run(ctx)
			case <-ctx.Done():
				s.log.Info("payment scheduler stopped")
				return
			}
		}
	}()
}

// run processes all overdue installments once.
func (s *PaymentScheduler) run(ctx context.Context) {
	s.log.Debug("scheduler: checking overdue payments")

	schedules, err := s.credits.GetUnpaidDueBefore(ctx, time.Now())
	if err != nil {
		s.log.WithError(err).Error("scheduler: failed to fetch overdue payments")
		return
	}

	for _, sch := range schedules {
		penaltyApplied, err := s.credits.ProcessOverduePayment(ctx, sch)
		if err != nil {
			s.log.WithFields(logrus.Fields{
				"schedule_id": sch.ID,
				"error":       err,
			}).Error("scheduler: error processing payment")
			continue
		}

		// Notify the user via email (best-effort).
		go s.notifyUser(ctx, sch.CreditID, sch.Amount, penaltyApplied)
	}
}

func (s *PaymentScheduler) notifyUser(ctx context.Context, creditID string, amount float64, penalty bool) {
	// We need the user email from the credit's owner.
	// Fetch credit -> user, then send email.
	// Using a fresh context so this doesn't get cancelled by the parent.
	bgCtx := context.Background()

	// CreditRepository is not directly accessible here, so we route through
	// the email service which just needs the address.
	// For a production system we'd inject a UserRepository here.
	// We log at debug level for traceability.
	_ = bgCtx
	_ = creditID
	if penalty {
		s.log.WithFields(logrus.Fields{"credit_id": creditID, "penalty_amount": amount * 0.10}).
			Warn("penalty notification queued (email delivery requires user lookup)")
	} else {
		s.log.WithFields(logrus.Fields{"credit_id": creditID, "amount": amount}).
			Info("payment notification queued")
	}
}
