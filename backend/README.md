# Backend API

This Go service exposes the marketplace catalog and a development checkout API backed by PostgreSQL.

## Requirements

- Go 1.22 or newer
- PostgreSQL with `backend/db/schema.sql` applied

The seeded demo activation codes are intentionally fictional and cannot be redeemed.

## Database setup

Create the local database and user (or use an existing PostgreSQL setup), then apply the schema and sample data in order:

```powershell
psql -U eneba_user -d eneba_db -f .\db\schema.sql
psql -U eneba_user -d eneba_db -f .\db\seed.sql
```

Run these commands from the `backend` directory. The seed targets a fresh schema and should only be applied once.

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
- `GET /api/products?q=hades&platform=Steam&region=Global` — lists matching products with `lowest_offer_price` and total `available_stock` across active offers. All filters are optional.
- `GET /api/products/2` or `GET /api/products/hades-2` — returns product data and all seller offers, including inactive offers and their available stock.
- `POST /api/orders` — allocates available keys and returns them after the transaction commits.

Example checkout body:

```json
{
  "customer_id": 7,
  "items": [
    { "seller_offer_id": 3, "quantity": 1 }
  ]
}
```

The order response includes its order number, currency, total, status, and purchased activation codes. An unavailable offer or insufficient stock returns HTTP `409`; the transaction rolls back without creating a partial order.

## Development-only checkout notice

This starter API does not authenticate customers, process payments, or protect returned activation codes. The client-supplied `customer_id` is for local testing only. Do not expose it publicly or use it for real purchases until authentication, payment authorization, and production-grade key handling are implemented.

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