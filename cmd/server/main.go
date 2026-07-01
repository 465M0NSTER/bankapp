package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bankapp/internal/config"
	"bankapp/internal/handlers"
	"bankapp/internal/repository"
	"bankapp/internal/scheduler"
	"bankapp/internal/service"

	_ "github.com/lib/pq"
	"github.com/sirupsen/logrus"
)

func main() {
	// ---------- Logger ----------
	log := logrus.New()
	log.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})
	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}
	lvl, err := logrus.ParseLevel(logLevel)
	if err != nil {
		lvl = logrus.InfoLevel
	}
	log.SetLevel(lvl)

	// ---------- Config ----------
	cfg := config.Load()

	// ---------- Database ----------
	db, err := sql.Open("postgres", cfg.DSN())
	if err != nil {
		log.WithError(err).Fatal("failed to open database connection")
	}
	defer db.Close()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		log.WithError(err).Fatal("database is unreachable")
	}
	log.Info("connected to PostgreSQL")

	// ---------- Repositories ----------
	userRepo := repository.NewUserRepository(db)
	accountRepo := repository.NewAccountRepository(db)
	cardRepo := repository.NewCardRepository(db)
	txRepo := repository.NewTransactionRepository(db)
	creditRepo := repository.NewCreditRepository(db)

	// ---------- External services ----------
	cbrSvc := service.NewCBRService(cfg.CBRMargin, log)
	emailSvc := service.NewEmailService(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, log)

	// ---------- Domain services ----------
	authSvc := service.NewAuthService(userRepo, cfg.JWTSecret, log)
	accountSvc := service.NewAccountService(accountRepo, txRepo, log)
	cardSvc := service.NewCardService(cardRepo, accountRepo, txRepo, []byte(cfg.HMACSecret), cfg.PGPKey, log)
	creditSvc := service.NewCreditService(creditRepo, accountRepo, txRepo, cbrSvc, log)
	analyticsSvc := service.NewAnalyticsService(accountRepo, txRepo, creditRepo)

	// ---------- Scheduler ----------
	sched := scheduler.New(creditSvc, userRepo, emailSvc, cfg.SchedulerIntervalHours, log)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sched.Start(ctx)

	// ---------- HTTP ----------
	h := handlers.New(authSvc, accountSvc, cardSvc, creditSvc, analyticsSvc, emailSvc, log)
	router := handlers.NewRouter(h, cfg.JWTSecret, log)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.HTTPPort),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown on SIGINT / SIGTERM.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.WithField("port", cfg.HTTPPort).Info("HTTP server started")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.WithError(err).Fatal("HTTP server error")
		}
	}()

	<-quit
	log.Info("shutting down...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.WithError(err).Error("server forced to shutdown")
	}

	cancel() // stop scheduler
	log.Info("server stopped cleanly")
}
