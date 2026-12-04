# Backend API

This Go service exposes the marketplace catalog and a development checkout API backed by PostgreSQL.

## Requirements

- Go 1.22 or newer
- PostgreSQL with `backend/db/schema.sql` and `backend/db/seed.sql` applied

The seeded demo activation codes are intentionally fictional and cannot be redeemed.

The seeded sample customer has no usable password; register a new email address to test sign-in and checkout.

## Database setup

Create the local database and user (or use an existing PostgreSQL setup), then apply the schema and sample data in order:

```powershell
psql -U eneba_user -d eneba_db -f .\db\schema.sql
psql -U eneba_user -d eneba_db -f .\db\seed.sql
```

Run these commands from the `backend` directory. The seed targets a fresh schema and should only be applied once.

For a database created before homepage sections were added, apply the homepage migration once; it creates the table and inserts sample homepage copy:

```powershell
psql -U eneba_user -d eneba_db -f .\db\migrations\001_homepage_sections.sql
```

New databases already get the table and sample content from `schema.sql` and `seed.sql`.

For an existing database, apply the authentication migration after the homepage migration. It creates expiring sessions and case-insensitive email uniqueness. If duplicate emails differ only by letter case, resolve those accounts before running the migration; it stops rather than merging or deleting them.

```powershell
psql -U eneba_user -d eneba_db -f .\db\migrations\002_auth_sessions.sql
```

If the seeded Steam Wallet title was previously imported as `Steam Wallet ????20`, this targeted update repairs that row without changing other products:

```sql
UPDATE products
SET title = U&'Steam Wallet \20AC20',
    description = U&'Add \20AC20 of wallet credit to a Steam account.'
WHERE id = 4
  AND platform = 'Steam'
  AND category = 'Gift Card'
  AND title = 'Steam Wallet ????20';
```

## Configuration

The service reads the following environment variables. Defaults are intended for local development:

| Variable | Default | Description |
| --- | --- | --- |
| `DB_HOST` | `localhost` | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `eneba_user` | PostgreSQL user |
| `DB_PASSWORD` | `eneba_pass` | PostgreSQL password |
| `DB_NAME` | `eneba_db` | PostgreSQL database |
| `DB_SSLMODE` | `disable` | PostgreSQL SSL mode |
| `DATABASE_URL` | unset | Optional full PostgreSQL connection URL; takes precedence over `DB_*` values |
| `SERVER_ADDR` | `:8080` | HTTP listen address |
| `CORS_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | Comma-separated allowed browser origins |

Start the API from this directory:

```powershell
go run .\cmd\server
```

## Endpoints

- `GET /api/health` — returns server and database health.
- `GET /api/homepage` — returns the active hero, best sellers ranked by completed sales, and featured offers with available stock. With no sales yet, featured products fill the best-seller block; offers without stock are excluded.
- `GET /api/products?q=hades&platform=Steam&region=Global` — lists matching products with `lowest_offer_price` and total `available_stock` across active offers. All filters are optional.
- `GET /api/products/2` or `GET /api/products/hades-2` — returns product data and all seller offers, including inactive offers and their available stock.
- `POST /api/auth/register` — creates a customer account and returns a bearer session.
- `POST /api/auth/login` — verifies an email/password and returns a bearer session.
- `GET /api/auth/me` — returns the signed-in customer for a valid bearer session.
- `POST /api/auth/logout` — revokes the current bearer session.
- `POST /api/orders` — requires a bearer session, allocates available keys for that account, and returns them after the transaction commits.
- `GET /api/orders` — requires a bearer session and returns only that customer's orders and purchased keys.

Homepage text, hero art, section titles, and the hero's target product are stored in `homepage_sections`. Best sellers count completed order items and prefer featured products when there is no sales history; featured offers are ranked by current lowest available price and are not represented as discounts.

Example checkout body:

```json
{
  "items": [
    { "seller_offer_id": 3, "quantity": 1 }
  ]
}
```

Send the session token in the `Authorization: Bearer <token>` header for checkout and order history. Registration accepts `email`, `password`, and `display_name`; passwords must be 8–72 bytes and are stored using bcrypt. Email addresses are trimmed and normalized to lowercase. Sessions contain 256-bit random tokens, store only their SHA-256 hashes in PostgreSQL, expire after seven days, and can be revoked at sign-out.

The order response includes its order number, currency, total, status, and purchased activation codes. An unavailable offer or insufficient stock returns HTTP `409`; the transaction rolls back without creating a partial order.

## Development-only authentication and checkout notice

Authentication protects checkout and order history, but this remains a starter marketplace: it does not process payments, verify email ownership, rate-limit login attempts, or provide account recovery. The frontend keeps the bearer token in tab-scoped `sessionStorage`; use HTTPS in deployment and consider an appropriately configured HttpOnly secure cookie and stronger operational controls before production use. Real activation codes still require production-grade secret storage and access auditing.

## Tests

Run handler/configuration tests from this directory:

```powershell
go test ./...
```

PostgreSQL integration tests create and drop a uniquely named schema inside the database configured by `TEST_DATABASE_URL`. Only set it to a disposable test database:

```powershell
$env:TEST_DATABASE_URL = 'postgres://eneba_user:eneba_pass@localhost:5432/eneba_test?sslmode=disable'
go test ./internal/marketplace -run TestCreateOrder -count=1
```