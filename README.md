# Billing App (Go + PostgreSQL)

A minimal, single-binary invoicing and billing app backed by PostgreSQL, with an embedded zero-dependency web UI.

## Features

- **Dashboard**: Collected, Outstanding, Overdue totals, and invoice/customer counts.
- **Invoices**: Create, edit, duplicate, void/reopen, delete, search, filter by status (`draft`, `sent`, `paid`, `overdue`, `void`), and automatic sequential numbering (`INV-2026-0001`).
- **Exact Money Math**: All amounts are stored in integer minor units (cents/paise) with basis-point tax rates and server-side total recalculation.
- **Payments**: Record partial or full payments (bank transfer, UPI, card, cash, check, other) with automatic paid/sent status updates.
- **Customers**: Manage clients with computed invoice counts, total billed, and balance due.
- **Business Settings**: Store business profile, tax ID/GSTIN, default currency, tax rate, invoice prefix, payment terms, and footer notes in PostgreSQL.
- **Print / Save PDF**: Clean `@media print` invoice view straight from the browser.

## Quick Start (Self-Contained Local Postgres)

```bash
cd billing-app
./start.sh   # initializes .pgdata on 127.0.0.1:5433, creates DB, starts app on http://127.0.0.1:8080
./stop.sh    # stops both the app and local PostgreSQL
```

## 1. Set up System PostgreSQL (Optional)

Using your local PostgreSQL instance:

```bash
sudo -u postgres psql -c "CREATE USER billing WITH PASSWORD 'billing';"
sudo -u postgres psql -c "CREATE DATABASE billing OWNER billing;"
```

Tables are created automatically on startup (`internal/store/schema.sql`).

## 2. Run

```bash
cd billing-app
export DATABASE_URL="postgres://billing:billing@localhost:5432/billing?sslmode=disable"
go run .
```

Open http://localhost:8080 in your browser.

Or build a standalone binary:

```bash
go build -o billing-app .
DATABASE_URL="postgres://billing:billing@localhost:5432/billing?sslmode=disable" ./billing-app
```

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/billing?sslmode=disable` | PostgreSQL connection string |
| `ADDR` | `:8080` | HTTP listen address |

## Tests

```bash
go test ./...
```

## Project Layout

- `main.go` — Server entrypoint, DB pool, auto-migration, embedded frontend
- `internal/billing/` — Exact integer money/tax calculation and validation + unit tests
- `internal/store/` — Embedded PostgreSQL schema and transactional data layer (`pgx/v5`)
- `internal/api/` — JSON REST API (`net/http`) and static/SPA file serving
- `web/` — Minimal embedded HTML/CSS/JS frontend
