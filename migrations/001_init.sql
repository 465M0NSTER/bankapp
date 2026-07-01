-- migrations/001_init.sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      VARCHAR(64)  NOT NULL UNIQUE,
    email         VARCHAR(255) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS accounts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    currency    VARCHAR(3)  NOT NULL DEFAULT 'RUB',
    balance     NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    is_credit   BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS cards (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id      UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    number_enc      TEXT NOT NULL,         -- PGP-encrypted card number
    expiry_enc      TEXT NOT NULL,         -- PGP-encrypted MM/YY
    cvv_hash        TEXT NOT NULL,         -- bcrypt hash of CVV
    hmac_sign       TEXT NOT NULL,         -- HMAC-SHA256 integrity sign of number
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS transactions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    from_account_id UUID REFERENCES accounts(id),
    to_account_id   UUID REFERENCES accounts(id),
    amount          NUMERIC(18,2) NOT NULL CHECK (amount > 0),
    type            VARCHAR(32) NOT NULL, -- deposit, withdraw, transfer, credit_payment, penalty
    description     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS credits (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id      UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    principal       NUMERIC(18,2) NOT NULL,
    interest_rate   NUMERIC(6,3) NOT NULL, -- annual %, key rate + margin
    term_months     INT NOT NULL,
    monthly_payment NUMERIC(18,2) NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'active', -- active, closed
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS payment_schedules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    credit_id       UUID NOT NULL REFERENCES credits(id) ON DELETE CASCADE,
    period_number   INT NOT NULL,
    due_date        DATE NOT NULL,
    amount          NUMERIC(18,2) NOT NULL,
    principal_part  NUMERIC(18,2) NOT NULL,
    interest_part   NUMERIC(18,2) NOT NULL,
    paid            BOOLEAN NOT NULL DEFAULT false,
    paid_at         TIMESTAMPTZ,
    penalty         NUMERIC(18,2) NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_accounts_user ON accounts(user_id);
CREATE INDEX IF NOT EXISTS idx_cards_account ON cards(account_id);
CREATE INDEX IF NOT EXISTS idx_tx_from ON transactions(from_account_id);
CREATE INDEX IF NOT EXISTS idx_tx_to ON transactions(to_account_id);
CREATE INDEX IF NOT EXISTS idx_credits_user ON credits(user_id);
CREATE INDEX IF NOT EXISTS idx_sched_credit ON payment_schedules(credit_id);
CREATE INDEX IF NOT EXISTS idx_sched_due ON payment_schedules(due_date) WHERE paid = false;
