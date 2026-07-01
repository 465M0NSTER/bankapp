# Bank Service — REST API (Go)

## Запуск

```bash
# 1. Запустить PostgreSQL + приложение
docker-compose up --build

# 2. Только PostgreSQL (для локальной разработки)
docker-compose up postgres

# 3. Собрать и запустить вручную
go mod tidy
go run ./cmd/server
```

## Переменные окружения

| Переменная               | По умолчанию              | Описание                         |
|--------------------------|---------------------------|----------------------------------|
| HTTP_PORT                | 8080                      | Порт HTTP-сервера                |
| DB_HOST                  | localhost                 | Хост PostgreSQL                  |
| DB_PORT                  | 5432                      | Порт PostgreSQL                  |
| DB_USER                  | postgres                  | Пользователь БД                  |
| DB_PASS                  | postgres                  | Пароль БД                        |
| DB_NAME                  | bankapp                   | Имя базы данных                  |
| JWT_SECRET               | change-me-in-production   | Секрет для подписи JWT           |
| HMAC_SECRET              | change-me-hmac-secret     | Секрет HMAC для карт             |
| PGP_KEY                  | change-me-pgp-passphrase  | Ключ PGP (pgcrypto)              |
| SMTP_HOST                | smtp.example.com          | SMTP-хост                        |
| SMTP_PORT                | 587                       | SMTP-порт                        |
| SMTP_USER                | noreply@example.com       | SMTP-логин                       |
| SMTP_PASS                |                           | SMTP-пароль                      |
| CBR_MARGIN               | 5.0                       | Маржа банка к ставке ЦБ (%)      |
| SCHEDULER_INTERVAL_HOURS | 12                        | Интервал шедулера (часы)         |
| LOG_LEVEL                | info                      | Уровень логирования logrus        |

## API

### Публичные эндпоинты

```
POST /register          — Регистрация пользователя
POST /login             — Вход, получение JWT-токена
```

### Защищённые эндпоинты (JWT: Authorization: Bearer <token>)

#### Счета
```
POST   /accounts                         — Создать счёт
GET    /accounts                         — Список счетов
POST   /accounts/{accountId}/deposit     — Пополнить счёт
POST   /accounts/{accountId}/withdraw    — Снять средства
GET    /accounts/{accountId}/predict?days=30 — Прогноз баланса
```

#### Переводы
```
POST /transfer           — Перевод между счетами
```

#### Карты
```
POST /cards              — Выпустить виртуальную карту
GET  /accounts/{accountId}/cards — Список карт счёта
POST /cards/pay          — Оплата картой
```

#### Кредиты
```
POST /credits                          — Оформить кредит
GET  /credits                          — Список кредитов
GET  /credits/{creditId}/schedule      — График платежей
```

#### Аналитика
```
GET /analytics           — Статистика доходов/расходов + кредитная нагрузка
```

## Примеры запросов

```bash
# Регистрация
curl -X POST http://localhost:8080/register \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","email":"alice@example.com","password":"secret123"}'

# Вход
curl -X POST http://localhost:8080/login \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"secret123"}'

# Создать счёт (TOKEN из /login)
curl -X POST http://localhost:8080/accounts \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"currency":"RUB"}'

# Пополнить счёт
curl -X POST http://localhost:8080/accounts/$ACCOUNT_ID/deposit \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"amount":10000}'

# Оформить кредит
curl -X POST http://localhost:8080/credits \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"account_id":"$ACCOUNT_ID","principal":100000,"term_months":12}'

# Аналитика
curl http://localhost:8080/analytics \
  -H "Authorization: Bearer $TOKEN"


# Перевод от Alice к Bob  
curl -X POST "http://localhost:8080/transfer" \
  -H "Authorization: Bearer $tokenAlice" \
  -H "Content-Type: application/json" \
  -d '{
    "from_account_id": "'"$accountAlice"'",
    "to_account_id": "'"$accountBob"'",
    "amount": 10000
  }'

```

## Тесты

```bash
go test ./...
```

## Архитектура

```
cmd/server/          — точка входа, main.go
internal/
  config/            — конфигурация из env
  models/            — структуры данных + валидация
  repository/        — SQL-запросы (lib/pq)
  service/           — бизнес-логика
  middleware/        — JWT-проверка
  handlers/          — HTTP-обработчики + роутер
  scheduler/         — автосписание кредитных платежей
migrations/          — SQL-миграции
```

## Безопасность

- Пароли: bcrypt
- Номер и срок карты: `pgp_sym_encrypt` (PostgreSQL pgcrypto)
- CVV: bcrypt
- Целостность данных карты: HMAC-SHA256
- Аутентификация: JWT HS256, 24 часа
- Права доступа проверяются в каждом сервисном методе

## Важно

- В config.go -> func DSN в конце указана строчка " search_path=bankapp". Удалить если в базе только одна схема. если несколько то поменять имя схемы.
