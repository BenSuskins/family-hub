# Family Hub — Developer Context

Family organization hub for chores, meals, recipes, calendars, shopping, and
inventory. The Go server is a JSON and media API for the native Apple clients.

## Endpoint Reference

`docs/endpoints.md` is the canonical list of every HTTP route (use case,
callers, security, runnable `curl` example). Whenever you add, remove, rename,
or change the auth or behavior of a route in
`server/internal/server/routes.go` or a handler, update that file in the same
change.

## Monorepo Layout

| Component | Directory | Description |
|-----------|-----------|-------------|
| Go API server | `server/` | HTTP API, business logic, SQLite |
| iOS app | `ios/` | SwiftUI native client |

### iOS targets

| Target | Directory | Notes |
|--------|-----------|-------|
| `FamilyHub` | `ios/FamilyHub/FamilyHub/` | The app |
| `FamilyHubWidgets` | `ios/FamilyHub/FamilyHubWidgets/` | WidgetKit extension |
| `GoalPlants` | `ios/FamilyHub/GoalPlants/` | Goal flower drawing, compiled into the app and the widgets |
| `ShareExtension` | `ios/FamilyHub/ShareExtension/` | Recipe share sheet |
| `FamilyHubWatch Watch App` | `ios/FamilyHub/FamilyHubWatch Watch App/` | Cook mode on the wrist |
| `FamilyHubKit` | `ios/FamilyHubKit/` | Shared models and networking, Foundation-only for Linux CI |

Only the app can run the OIDC flow. It mirrors the server URL and long-lived
API token into the shared app group so extensions can read them. See
`SharedContainer` in FamilyHubKit. Put new extension logic in FamilyHubKit.

## Architecture

Chores, household data, recipes, user administration, categories, tokens, and settings flow through feature application operations to SQLite adapters. Some other handlers still call repositories directly.

```
server/
├── internal/
│   ├── application/     # Feature operations and storage ports
│   ├── domain/          # Feature rules
│   ├── config/          # Environment parsing
│   ├── database/        # DB connection and migration runner
│   ├── models/          # Domain types
│   ├── repository/      # Interfaces and SQLite implementations
│   ├── services/        # Business logic and external URL guards
│   ├── handlers/        # JSON and binary API handlers
│   ├── middleware/      # Bearer auth and admin enforcement
│   ├── server/          # Chi router wiring
│   └── testutil/        # Shared test helpers
```

## Key Patterns

**Repositories** — SQLite adapters live in `internal/repository/`. Migrated feature ports
live in their application packages; other repository interfaces remain beside
their implementations. Repository tests use in-memory SQLite (`:memory:`).

**Chores** — Chore operations and storage ports live in
`internal/application/chores/`. Chore rules live in `internal/domain/chores/`.
The SQLite adapter implements the ports. Shared adapter contracts live in
`internal/contracttests/`.

**Household data** — Meal, inventory, shopping, scratchpad, and home settings
operations live in `internal/application/`. Their rules live in the matching
`internal/domain/` packages when needed. Shopping restock and inventory writes
commit together through a shopping-owned transaction and transaction-scoped
inventory capability. Inventory stock changes use an immutable domain transition
and a compare-and-swap update; SQLite preserves legacy stored values.
Shared stock and shopping contracts live in `internal/contracttests/`.

**External data** — Calendar subscriptions and feeds, recipe import, rail,
departure estimates, and weather use feature packages in
`internal/application/`. External HTTP and parsing adapters remain in
`internal/services/`. Calendar view and display commute operations combine
feature capabilities through consumer-owned ports. The calendar cache uses stale
data when a refresh fails.
Recipe catalogue operations live in `internal/application/recipes/`; legacy
instruction and timer rules live in `internal/domain/recipes/`. The image
handler remains a media adapter.

**Displays and notifications** — Pairing and display settings live in
`internal/application/displays/`. SQLite commits a claimed display and token
together. Broadcasts, reminder delivery, and device registration live in
`internal/application/notifications/`; APNs and reminder configuration
adapters remain in `internal/services/`. The SQLite delivery claim completes
before a notification is sent.

**Goals** — Goal operations live in `internal/application/goals/` and period,
pace and streak rules in `internal/domain/goals/`. Each goal has one
`goal_periods` row per week, month or year, and streaks are calculated from
those rows. A period accepts progress for 48 hours after it ends. A worker and
every goal request open new periods and close old ones. Progress uses a
client-supplied ID so a retry cannot count twice. Deleting archives a goal. People can choose
a goal's flower; an empty `flower` lets the app pick one, and an edit that
leaves it out keeps the saved one.
Weekly check-ins go only to the person's own devices. Giving someone else a goal
queues a notification in the same transaction, and a worker sends it. The Goals
widget saves its entry ID before sending, so a repeated tap cannot count twice.

**Bills** — Bill, pay and split operations live in `internal/application/bills/`
and their rules in `internal/domain/bills/`. Amounts are whole pence. Bills are
direct debits, so they have no paid state. The server stores pay and the split;
`FamilyHubKit` works out the breakdown. Do not save pay on the device or show it
on a wall display.

**Home upkeep** — Jobs, completions and reminders live in
`internal/application/upkeep/` and their rules in `internal/domain/upkeep/`.
The next due date counts from the day a job was done. Completions use a
client-supplied ID so a retry cannot count twice. Upkeep has no paperwork and
no link to Bills.

**Startup and shutdown** — `server/internal/server/` composes shared HTTP and
worker dependencies. `server/main.go` configures push and starts them.
`server/lifecycle.go` cancels workers and drains HTTP on shutdown.
Calendar background refreshes use the server lifetime. Keep worker intervals
and the bounded shutdown behavior when changing startup.

**Services** — Other business logic lives in `internal/services/`. Avoid direct
repository access from handlers when logic belongs in a service.

**Authentication** — Identity exchange and account setup live in
`internal/application/identity/`; `internal/services/oidc_provider.go` calls
the OIDC user-info endpoint. `POST /api/auth/exchange` exchanges an OIDC bearer
token for a Family Hub API token. All other authenticated routes require
`Authorization: Bearer <token>`. Admin routes also require the admin role.
The API does not issue web sessions. An opt-in setting serves the API explorer.

**Errors and media** — API errors use a JSON object with an `error` field.
Image and database backup routes return binary data on success.

**SSRF guard** — Any handler that fetches an external URL for a user must use
`services.ValidateExternalURL` and `services.NewSafeHTTPClient` in
`services/safenet.go`.

## Feature Map

| Area | Handler | Service | Notes |
|------|---------|---------|-------|
| Chores | `handlers/api.go` | `application/chores/`, `domain/chores/` | Recurrence: daily, weekly, monthly, custom cron |
| Calendar | `handlers/api.go`, `handlers/calendar_subscriptions_api.go` | `application/calendar/`, `services/ical_fetcher.go` | Unified events and admin-managed iCal feeds |
| Weather and departures | `handlers/household.go` | `application/weather/`, `application/commute/` | Forecasts and driving estimates |
| Trains | `handlers/commute.go`, `handlers/display_commute.go` | `application/commute/`, `services/commute.go` | Huxley rail provider |
| Meals | `handlers/api.go` | `application/meals/` | Weekly planner backed by `meal_plans` |
| Recipes | `handlers/api.go` | `application/recipes/`, `domain/recipes/`, `services/recipe_extractor.go` | URL import and API CRUD; share sheet uses JSON routes |
| Inventory | `handlers/api_inventory.go` | `application/inventory/`, `domain/inventory/` | Areas, items, stock |
| Bills | `handlers/bills.go` | `application/bills/`, `domain/bills/` | Household bills, take-home pay and how bills are split |
| Home upkeep | `handlers/upkeep.go` | `application/upkeep/`, `domain/upkeep/`, `application/notifications/upkeep_reminders.go` | Services, checks and renewals with history and reminders |
| Goals | `handlers/goals.go` | `application/goals/`, `domain/goals/`, `application/notifications/goal_check_ins.go`, `goal_assignments.go` | Weekly, monthly and annual goals with personal check-ins and new-goal notifications |
| Shopping | `handlers/shopping.go` | `application/shopping/`, `domain/shopping/` | Shared shopping list |
| Scratchpad | `handlers/scratchpad.go` | `application/scratchpad/`, `domain/scratchpad/` | Shared drawing |
| Home settings | `handlers/household.go` | `application/household/`, `domain/household/` | Location and time zone |
| Displays | `handlers/display_pairing.go` | `application/displays/` | Claim creates a display and token atomically |
| Reminders | `handlers/chore_reminders.go` | `application/notifications/` | Chore and bin reminders use SQLite delivery claims |
| Broadcasts | `handlers/broadcasts.go` | `application/notifications/` | Claim delivery before sending |
| Dashboard and bins | `handlers/api.go`, `handlers/bin_collections.go` | `application/dashboard/`, `application/bins/` | Dashboard reads and bin calendar management |
| Admin | `handlers/api.go`, `handlers/backup.go` | `application/users/`, `categories/`, `identity/`, `household/` | User, category, token and settings operations; backup/restore remain infrastructure |

## Gotchas

- `modernc.org/sqlite` is pure Go (no CGO). Use `:memory:` for isolated tests.
- Database migrations run automatically on startup from
  `internal/database/migrations/`.
- OIDC tokens are accepted only by `/api/auth/exchange`; other API routes need
  the long-lived Family Hub Bearer token.

## Testing

- Tests are table-driven where practical.
- Repository tests use in-memory SQLite.
- Prefer fakes over mocks; fake implementations live alongside the interface.
- Run server tests: `cd server && go test ./...`.
- Run FamilyHubKit API contract tests from the iOS project’s documented test
  workflow.

## Lint

CI fails on any lint violation. Fix the code rather than disabling the rule.

- Go: `cd server && golangci-lint run ./...` (v2.16.0, rules in
  `server/.golangci.yml`). Tests follow the same rules.
- Swift: `cd ios && swiftlint lint --strict` (0.65.1, rules in
  `ios/.swiftlint.yml`). Do not pass `--config`: test folders have their own
  `.swiftlint.yml`, which allows force unwrapping.
- Web: `cd web && bun run lint && bun run format:check` (rules in
  `web/eslint.config.mjs`). `bun run format` fixes the formatting.

## Dev Workflow

```bash
cd server && make run
cd server && make test
cd server && make docker-dev
cd server && make docker-prod
```
