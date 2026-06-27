# Repository Guidelines

## Project Structure & Module Organization

This is a small Go billing API using Gin for HTTP routing, GORM for persistence, and SQLite for local storage.

- `main.go` wires the database, router, and HTTP endpoints.
- `db/` owns database initialization and GORM migration setup.
- `handlers/` contains Gin request handlers for customers, invoices, and payments.
- `models/` defines GORM models and JSON field names.
- `webui/` contains the embedded, server-rendered developer console, templates, CSS, and tests.
- `billing.db` is the local SQLite database file created/used by the app.

Keep new domain types in `models/`, endpoint logic in `handlers/`, UI code in `webui/`, and shared persistence setup in `db/`. Add tests next to the package they exercise using Go’s standard `_test.go` convention.

## Build, Test, and Development Commands

- `go run .` starts the API and developer console at `http://localhost:8080/ui` and runs GORM auto-migrations.
- `go build ./...` compiles all packages and catches type/import issues.
- `go test ./...` runs the full test suite.
- `go fmt ./...` formats all Go files.
- `go mod tidy` cleans module requirements after dependency changes.

Example local smoke check after `go run .`:

```sh
curl http://localhost:8080/customers
```

## Coding Style & Naming Conventions

Use idiomatic Go formatting with tabs as produced by `gofmt`; do not hand-align code. Package names should stay short and lowercase, as in `db`, `handlers`, and `models`. Exported functions and types use PascalCase (`CreateCustomer`, `Invoice`); local variables use camelCase. Keep JSON tags stable because they are part of the API contract, for example `customerId` and `invoiceId`.

## Testing Guidelines

Use Go’s built-in `testing` package unless a test helper is clearly needed. Name test files `*_test.go` and test functions `TestXxx`. Prefer handler tests built with `net/http/httptest` and a temporary SQLite database instead of writing to `billing.db`. Run `go test ./...` before submitting changes.

## Commit & Pull Request Guidelines

No Git history is available in this checkout, so use concise imperative commit messages such as `Add invoice validation` or `Fix payment response status`. Pull requests should include a short description, testing performed, any schema/API changes, and linked issues when relevant. Include example requests or responses when changing endpoint behavior.

## Security & Configuration Tips

Do not commit secrets or environment-specific credentials. Treat `billing.db` as local development data; avoid relying on its contents in tests or reviews. Validate incoming request data before persisting it, especially amounts, IDs, and dates.
