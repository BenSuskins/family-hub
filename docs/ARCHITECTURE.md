# Architecture

> System design, components, and request flows for Family Hub.

## Overview

Family Hub has a Go JSON and media API backed by SQLite, a native SwiftUI app,
and a separately deployed Next.js wall display. Admins pair and configure each
display in iOS. Each paired display uses its own limited, revocable credential.

## Diagram

```mermaid
flowchart LR
    iOS[iOS app and extensions] -->|JSON and media, member token| API[Go API]
    Display[Paired wall display] -->|Limited display token| API
    iOS -.->|PKCE sign-in| OIDC[OIDC provider]
    API --> DB[(SQLite)]
    API -->|Push notifications| APNs[Apple Push Notification service]
    APNs --> iOS
    API -.->|Fetch| External[External iCal and recipe URLs]
    API -.->|Weather, commute, and departure data| Providers[External providers]
```

## Components

| Component | Responsibility | Location |
|-----------|---------------|----------|
| Go API | Chi router, authentication, JSON and media routes | `server/internal/server/`, `server/internal/adapters/httpapi/` |
| Chore application | Chore operations, transaction and storage ports | `server/internal/application/chores/` |
| Chore domain | Resolution, recurrence, overdue and assignment rules | `server/internal/domain/chores/` |
| Household applications | Meal, inventory, shopping, scratchpad and home settings operations and storage ports | `server/internal/application/` |
| Household domain | Inventory, shopping, scratchpad and home settings rules | `server/internal/domain/` |
| Goals | Goal operations and storage ports; period, pace and streak rules | `server/internal/application/goals/`, `server/internal/domain/goals/` |
| Bills | Bill, pay and split operations, storage port and rules | `server/internal/application/bills/`, `server/internal/domain/bills/` |
| Home upkeep | Job, completion and reminder operations, storage port and due date rules | `server/internal/application/upkeep/`, `server/internal/domain/upkeep/` |
| Integration applications | Calendar, recipe import, weather, rail and departure operations | `server/internal/application/calendar/`, `recipes/`, `commute/`, `weather/` |
| Dashboard and bins | Dashboard read orchestration, bin schedule and parser ports | `server/internal/application/dashboard/`, `bins/` |
| Identity | OIDC exchange, account setup and token administration operations and ports | `server/internal/application/identity/` |
| Displays and notifications | Pairing, settings, broadcasts and reminder delivery ports | `server/internal/application/displays/`, `notifications/` |
| Backups | Port for copying and replacing the database | `server/internal/application/backups/` |
| Storage | SQLite implementations of the storage ports, connection and startup migrations | `server/internal/adapters/sqlite/` |
| Providers | One package per provider: APNs, Google Maps, Huxley, OIDC, Open-Meteo, iCal and recipe import | `server/internal/adapters/` |
| Feature connections | Adapters that let one feature use another through its own port | `server/internal/adapters/features/` |
| iOS app and extensions | Native household client, widgets, Watch app, and shared models | `ios/` |
| Web client | QR pairing state and household wall display | `web/` |

### Backend ports and adapters

The chore application exposes operations for creation, resolution, definitions,
forecasting, and assignment. HTTP handlers and the overdue worker call those
operations. The application defines the storage and transaction interfaces in
`server/internal/application/chores/ports.go`. SQLite adapters implement them in
`server/internal/adapters/sqlite/`; startup connects them in `server/internal/server/`
and `server/main.go`. A timezone function, operation clock, ID source and recurrence parser are
injected at startup.

Chore completion and skipping use immutable resolution transitions. Recurrence,
overdue checks, and assignee rotation use domain rules in
`server/internal/domain/chores/`. A transaction groups chore, assignment, and
series writes. Shared tests exercise the in-memory fake and SQLite adapters,
including rollback, concurrent completion, recurrence and rotation.

Meals, inventory, shopping, scratchpad, and home settings also use feature-owned
application operations and storage interfaces. Their HTTP handlers call those
operations and SQLite implements the storage interfaces. HTTP and SQLite map
meal, scratchpad, and home settings values at their boundaries. The scratchpad
domain protects drawing transitions, while storage restores existing drawings
without rejecting legacy data. Shared fake and SQLite contracts cover these
storage ports.
Inventory stock changes
use an immutable domain transition and a compare-and-swap update so concurrent
changes are not lost. HTTP and SQLite map inventory values at their boundaries;
SQLite restores legacy stock without rewriting it. Shopping
owns the transaction operations for purchase and restock. A transaction-scoped
inventory capability commits stock, purchase claims and shopping state together.
Startup connects SQLite adapters to those ports. Shared fake and SQLite contracts
cover stock changes, rollback and shopping restocks.
Calendar view operations combine chores, forecasts, feeds and meals through
consumer-owned ports. Calendar feed caching uses a storage port and a feed port;
the iCal adapter provides safe HTTP fetching and parsing. Display commute
operations select scheduled rail boards and retain partial-failure status. Rail and weather
operations own their caches and call provider interfaces. Weather uses feature-owned
location and forecast values, with HTTP response mapping in the handler and provider
response mapping in the Open-Meteo adapter. Rail and departure operations own
their values; HTTP, Huxley, calendar and driving adapters map their boundaries.
Departure estimates use calendar and driving interfaces. Startup connects these operations to the
SQLite and external provider adapters. Application tests use provider fakes;
existing HTTP and provider tests cover the adapters. Calendar subscription
administration uses an application-owned storage interface. Recipe import owns
the fallback order and calls source and parser ports; the recipe adapter keeps
URL validation, HTTP fetching, and format parsing. Recipe catalogue operations
use separate storage, media-write and meal-unlink capabilities. HTTP and SQLite
adapters map recipe values explicitly; the domain provides legacy instruction
and timer rules. Shared contracts cover calendar storage, core recipe import,
and recipe catalogue storage.

Dashboard operations combine chores, meals, household time zone and bin
schedules through consumer-owned ports. Bin operations validate imports, save
schedules and manage reminders through parser and storage ports. Adapters in
`server/internal/adapters/features/` connect these capabilities at startup. Shared
fake and SQLite contracts cover bin schedule storage; router tests cover the
HTTP responses and access rules.

Display pairing operations generate credentials through injected functions and
use a storage port. The SQLite claim transaction writes the display, token, and
challenge state together. Broadcast operations prepare and claim delivery state
before invoking the APNs sender. Display settings use feature-owned preferences;
HTTP and SQLite map their own representations. SQLite reads legacy settings
without rewriting them. Chore and bin reminder operations claim
each delivery before sending and retain retry and invalid-device handling.
Shared fake and SQLite contracts cover concurrent claims and settings, and
tests cover rollback and send ordering.

Goal operations write a progress entry and its period result in one transaction.
Each goal has one row per week, month or year, and streaks are calculated from
those rows. Opening and closing periods is idempotent; it runs in a worker and
before goal reads and writes. Goal check-ins reuse the reminder delivery claim
but send only to the devices of the person whose check-in is due. Giving someone
else a goal writes one pending delivery per device in the same transaction. A
worker checks that the goal, person and preference still apply, then claims and
sends it. Unsent deliveries expire after 24 hours.

Identity exchange calls an OIDC provider port and user and token storage ports.
The HTTP adapter limits response size and request duration. Existing accounts
retain their roles, and each client replaces only its own token. The legacy
first-user role selection and token replacement are separate storage operations;
follow-up reviews track their concurrency and failure behavior.

User, category, token and general settings operations use application-owned
ports. HTTP handlers map their responses and SQLite adapters implement storage.
Shared fake and SQLite contracts cover these storage capabilities. The
profile and image handlers read binary data through small interfaces of their own.
Reminder settings are parsed in `server/internal/adapters/storedsettings/`.

`server/internal/server/` composes shared HTTP and worker dependencies.
`server/main.go` configures push and starts them. Operation clocks and external
HTTP clients are injectable; some SQLite adapter timestamps still use wall time. A signal
cancels the worker context and in-flight calendar refreshes. The server stops
accepting requests and drains active requests and workers for up to 30 seconds;
it closes active HTTP connections if the deadline expires. Chore, bin
goal and upkeep reminders, and new-goal notifications, run every 30 seconds. The overdue checker and goal period
updates run every five minutes.
The database restore adapter retains its separate restart path.

## Member request flow

```mermaid
sequenceDiagram
    participant C as iOS app
    participant O as OIDC provider
    participant X as API token exchange
    participant R as Chi router and middleware
    participant H as Handler
    participant S as Service
    participant D as SQLite repository
    C->>O: Public client PKCE sign-in
    O-->>C: OIDC bearer token
    C->>X: POST /api/auth/exchange
    X-->>C: Client-scoped Family Hub API token
    C->>R: Authenticated API request with Bearer token
    R->>H: Resolve user and authorization
    H->>S: Run chore operation
    S->>D: Read or write household data
    D-->>S: Result
    S-->>H: Operation result
    H-->>C: JSON or media response
```

The diagram above shows the chore operation path. Other features can take
different paths.

The iOS app runs the public OIDC PKCE flow and mirrors its server URL and
long-lived API token into the shared app group for extensions. Admin routes
also require the admin role. The API does not create browser sessions. An optional developer setting serves
the API explorer.

Wall displays are paired by an authenticated admin through the iOS app. The
server issues a separate display credential for each display. Display routes
restrict access to household data and supported display actions; revoking the
display does not revoke the pairing user's account.

Public API routes are `/health`, `/api/client-config`, and the OIDC token
exchange. Other member routes require a Family Hub Bearer token. See the
[endpoint reference](endpoints.md) for the full route list and caller access.

## External URL guard

Handlers that fetch user-provided URLs, including iCal subscriptions and recipe
imports, use `safehttp.ValidateExternalURL` and
`safehttp.NewClient` in `server/internal/adapters/safehttp/`. This blocks private IP
ranges and non-HTTP(S) schemes.

## Data and client state

SQLite is the system of record for household data and per-display section
settings. Database migrations run during server startup. The iOS app uses
SwiftData as a cache and does not support offline writes. The wall display
stores its own token and a read-only data snapshot in browser local storage.
Display credentials have a separate scope from member tokens.

## External dependencies

| Service | Purpose | Failure mode |
|---------|---------|--------------|
| OIDC provider | Sign-in for iOS | Sign-in and token exchange fail |
| External iCal feeds | Calendar subscriptions | Feed refresh fails; previously stored events remain |
| Recipe URLs | Recipe import | Import returns an API error |
| Open-Meteo | Weather data | Weather becomes unavailable |
| National Rail provider | Commute departures | Train results become unavailable |
| Google Maps APIs | Home departure estimates | Departure estimates become unavailable |
| Apple Push Notification service | Chore and bin reminders, goal notifications and family broadcasts | Push delivery fails or remains pending |

## Key decisions

- **Display-only web client.** The web app is deployed separately from the Go
  API and serves only pairing and the paired wall display.
- **Scoped credentials.** Member and display credentials have distinct
  access. A display credential cannot call member or admin routes.
- **Public PKCE OIDC client.** No client secret is stored in the server.
- **Pure-Go SQLite.** `modernc.org/sqlite` removes the CGO toolchain dependency;
  tests use in-memory databases.
- **No offline writes on iOS.** SwiftData is a cache; mutations require
  connectivity.
- **Chore ports and adapters.** The chore application owns storage interfaces;
  SQLite provides their implementation.
- **Migrations run on startup.** Deployment does not require a separate
  migration step.
