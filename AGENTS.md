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
| `Shared` | `ios/FamilyHub/Shared/` | Colours, sizes and goal flowers, compiled into the app and the widgets |
| `ShareExtension` | `ios/FamilyHub/ShareExtension/` | Recipe share sheet |
| `FamilyHubWatch Watch App` | `ios/FamilyHub/FamilyHubWatch Watch App/` | Cook mode on the wrist |
| `FamilyHubKit` | `ios/FamilyHubKit/` | Shared models and networking, Foundation-only for Linux CI |

Only the app can run the OIDC flow. It mirrors the server URL and long-lived
API token into the shared app group so extensions can read them. See
`SharedContainer` in FamilyHubKit. Put new extension logic in FamilyHubKit.

## Architecture

The server uses ports and adapters. Dependencies point inwards: adapters import
application packages, and application packages import domain packages. Lint and
`internal/architecture/` check this.

```
server/
├── internal/
│   ├── application/     # Feature operations and the ports they need
│   ├── domain/          # Feature rules
│   ├── adapters/
│   │   ├── httpapi/     # JSON and binary API handlers
│   │   ├── middleware/  # Bearer auth and admin enforcement
│   │   ├── sqlite/      # Storage ports, connection and migrations
│   │   ├── features/    # Connects one feature to another's port
│   │   └── .../         # One package per provider or format
│   ├── server/          # Startup wiring and Chi routes
│   ├── config/          # Environment parsing
│   └── testutil/        # Shared test helpers
```

## Key Patterns

**Layers** — Domain and application packages do not import `database/sql`,
`encoding/json`, `net/http` or an adapter, and features do not import each other.
Handlers call application operations, never storage. Clocks, IDs and secrets are
passed in at startup.

**Telemetry** — `internal/adapters/telemetry/` holds logs, metrics, trace IDs and
redaction. It is the same in every Go service: edit it in `repo-templates`, never here.
Never log a name, a user ID, a calendar address or anything a person typed. Run workers
through `telemetry.Work` and wrap HTTP clients with `telemetry.Client`.

**Storage** — SQLite adapters live in `internal/adapters/sqlite/`. The ports they
satisfy live in the application packages. Tests use in-memory SQLite (`:memory:`).
Read rows with scany's `sqlscan.Select` and `sqlscan.Get`, which match each column to
the field of the same name (`created_by_user_id` to `CreatedByUserID`). Name a computed
column with `AS`.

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
`internal/application/`. Each provider has its own
package in `internal/adapters/`. Calendar view and display commute operations combine
feature capabilities through consumer-owned ports. The calendar cache uses stale
data when a refresh fails.
Recipe catalogue operations live in `internal/application/recipes/`; legacy
instruction and timer rules live in `internal/domain/recipes/`. The image
handler remains a media adapter.

**Displays and notifications** — Pairing and display settings live in
`internal/application/displays/`. SQLite commits a claimed display and token
together. Broadcasts, reminder delivery, and device registration live in
`internal/application/notifications/`; APNs is in
`internal/adapters/apns/` and reminder settings in
`internal/adapters/storedsettings/`. The SQLite delivery claim completes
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
on a wall display. The Bills widget saves bill amounts only.

**Home upkeep** — Jobs, completions and reminders live in
`internal/application/upkeep/` and their rules in `internal/domain/upkeep/`.
The next due date counts from the day a job was done. Completions use a
client-supplied ID so a retry cannot count twice. Upkeep has no paperwork and
no link to Bills.

**Small widgets** — Each `HubWidgetSource` is one small widget. `FamilyHubKit`
builds its `HubWidgetData`; the extension only draws it. The app publishes a
snapshot when a list loads, and the widget fetches when that is stale. A snapshot
is not shown after `validUntil`. Set `hides` on anything a shared screen must not show.

**Cooking pages** — `POST /api/recipes/{id}/cook-link` signs a code that opens
`/cook/{code}` without signing in. The page carries schema.org `Recipe` data, which
Safari on HomeView turns into steps. The iOS recipe screen offers it with Handoff.

**Startup and shutdown** — `server/internal/server/` composes shared HTTP and
worker dependencies. `server/main.go` configures push and starts them.
`server/lifecycle.go` cancels workers and drains HTTP on shutdown.
Calendar background refreshes use the server lifetime. Keep worker intervals
and the bounded shutdown behavior when changing startup.

**Authentication** — Identity exchange and account setup live in
`internal/application/identity/`, which also checks tokens for the middleware;
`internal/adapters/oidc/` calls the OIDC user-info endpoint. `POST /api/auth/exchange` exchanges an OIDC bearer
token for a Family Hub API token. All other authenticated routes require
`Authorization: Bearer <token>`. Admin routes also require the admin role.
The API does not issue web sessions. An opt-in setting serves the API explorer.

**Errors and media** — API errors use a JSON object with an `error` field.
Image and database backup routes return binary data on success. `/cook/{code}`
returns HTML, including its errors.

**SSRF guard** — Any handler that fetches an external URL for a user must use
`safehttp.ValidateExternalURL` and `safehttp.NewClient` in
`internal/adapters/safehttp/`.

## Feature Map

| Area | Handler in `adapters/httpapi/` | Service | Notes |
|------|---------|---------|-------|
| Chores | `chores.go` | `application/chores/`, `domain/chores/` | Recurrence: daily, weekly, monthly, custom cron |
| Calendar | `calendar.go`, `calendar_subscriptions_api.go` | `application/calendar/`, `adapters/ical/` | Unified events and admin-managed iCal feeds |
| Weather and departures | `household.go` | `application/weather/`, `application/commute/` | Forecasts and driving estimates |
| Trains | `commute.go`, `display_commute.go` | `application/commute/`, `adapters/huxley/` | Huxley rail provider |
| Meals | `meals.go` | `application/meals/` | Weekly planner backed by `meal_plans` |
| Recipes | `recipes.go` | `application/recipes/`, `domain/recipes/`, `adapters/recipeimport/` | URL import and API CRUD; share sheet uses JSON routes |
| Inventory | `api_inventory.go` | `application/inventory/`, `domain/inventory/` | Areas, items, stock |
| Bills | `bills.go` | `application/bills/`, `domain/bills/` | Household bills, take-home pay and how bills are split |
| Home upkeep | `upkeep.go` | `application/upkeep/`, `domain/upkeep/`, `application/notifications/upkeep_reminders.go` | Services, checks and renewals with history and reminders |
| Goals | `goals.go` | `application/goals/`, `domain/goals/`, `application/notifications/goal_check_ins.go`, `goal_assignments.go` | Weekly, monthly and annual goals with personal check-ins and new-goal notifications |
| Shopping | `shopping.go` | `application/shopping/`, `domain/shopping/` | Shared shopping list |
| Scratchpad | `scratchpad.go` | `application/scratchpad/`, `domain/scratchpad/` | Shared drawing |
| Home settings | `household.go` | `application/household/`, `domain/household/` | Location and time zone |
| Displays | `display_pairing.go` | `application/displays/` | Claim creates a display and token atomically |
| Reminders | `chore_reminders.go` | `application/notifications/` | Chore and bin reminders use SQLite delivery claims |
| Broadcasts | `broadcasts.go` | `application/notifications/` | Claim delivery before sending |
| Dashboard and bins | `api.go`, `bin_collections.go` | `application/dashboard/`, `application/bins/` | Dashboard reads and bin calendar management |
| Admin | `administration.go`, `backup.go` | `application/users/`, `categories/`, `identity/`, `household/`, `backups/` | User, category, token and settings operations; backups copy and replace the database file |

## Gotchas

- `modernc.org/sqlite` is pure Go (no CGO). Use `:memory:` for isolated tests.
- Database migrations run automatically on startup from
  `internal/adapters/sqlite/migrations/`.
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
  `server/.golangci.yml`). Tests follow the same rules, except
  the 120-character line limit. `golangci-lint fmt ./...` fixes the formatting.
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
