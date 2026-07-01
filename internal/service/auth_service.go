package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"bankapp/internal/models"
	"bankapp/internal/repository"

	"github.com/sirupsen/logrus"
)

var (
	ErrUserExists        = errors.New("user with this email or username already exists")
	ErrInvalidCredentials = errors.New("invalid email or password")
)

// AuthService implements registration and login business logic.
type AuthService struct {
	users     *repository.UserRepository
	jwtSecret string
	log       *logrus.Logger
}

func NewAuthService(users *repository.UserRepository, jwtSecret string, log *logrus.Logger) *AuthService {
	return &AuthService{users: users, jwtSecret: jwtSecret, log: log}
}

// Register validates uniqueness, hashes the password and creates the user.
func (s *AuthService) Register(ctx context.Context, req *models.RegisterRequest) (*models.User, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	exists, err := s.users.ExistsByEmailOrUsername(ctx, req.Email, req.Username)
	if err != nil {
		return nil, fmt.Errorf("check uniqueness: %w", err)
	}
	if exists {
		return nil, ErrUserExists
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u := &models.User{Username: req.Username, Email: req.Email, PasswordHash: hash}
	id, err := s.users.Create(ctx, u)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	u.ID = id

	s.log.WithFields(logrus.Fields{"user_id": id, "email": req.Email}).Info("user registered")
	return u, nil
}

// Login verifies credentials and issues a JWT.
func (s *AuthService) Login(ctx context.Context, req *models.LoginRequest) (string, time.Time, error) {
	if err := req.Validate(); err != nil {
		return "", time.Time{}, err
	}

	u, err := s.users.GetByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", time.Time{}, ErrInvalidCredentials
		}
		return "", time.Time{}, fmt.Errorf("get user: %w", err)
	}

	if !ComparePassword(u.PasswordHash, req.Password) {
		return "", time.Time{}, ErrInvalidCredentials
	}

	token, expiresAt, err := GenerateJWT(u.ID, s.jwtSecret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("generate jwt: %w", err)
	}

	s.log.WithField("user_id", u.ID).Info("user logged in")
	return token, expiresAt, nil
}
