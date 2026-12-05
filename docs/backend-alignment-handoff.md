# Backend architecture alignment handoff

> Resume the Family Hub Go backend migration to ports and adapters.

This is a snapshot of the work as of 5 December 2026, based on `main` at
`ad9085e`. The migration is in progress. Check the current branch, PRs and
[Workboard](#separate-follow-ups) before starting another stage. The current
system design is in [Architecture](ARCHITECTURE.md), and the canonical HTTP
route reference is [Endpoints](endpoints.md).

## Goal and constraints

Group application and domain code by feature. Keep business rules independent
of HTTP, SQL, concrete adapters and external clients. Define outbound interfaces
in the application package that consumes them. Application methods are inbound
operations; they do not each need an interface. Connect real dependencies at
startup. Keep HTTP request and response types in handlers and persistence records
and database errors in adapters.

Preserve routes, JSON, authentication, stored data and client behavior. Keep the
SQLite schema unchanged unless a repair is separately reviewed. Where a legacy
record conflicts with a stronger rule, preserve it through an explicit adapter
mapping and document the repair; do not silently reject or rewrite it. Keep
backup and media as explicit infrastructure capabilities. Deployment and
unrelated web and iOS fixes are outside this migration.

Use private state and validated construction and restoration for aggregates
where transitions enforce real rules. Return new state for transitions and copy
mutable inputs and outputs. Use feature-owned transaction interfaces for
coordinated writes; application feature packages must not import each other.

## Work merged

| Area | Current result | Relevant PRs |
|------|----------------|--------------|
| Contracts | OpenAPI 3.1, real-router contract checks and the optional API explorer. `API_DOCS_ENABLED=true` enables the explorer; it is off by default. | [#144](https://github.com/BenSuskins/family-hub/pull/144) |
| Chores | Application operations, domain rules, transaction ports and fake/SQLite contracts. Some chore code still uses shared models. | [#145](https://github.com/BenSuskins/family-hub/pull/145), [#150](https://github.com/BenSuskins/family-hub/pull/150), [#151](https://github.com/BenSuskins/family-hub/pull/151) |
| Household | Meal, home, scratchpad, inventory and shopping operations. Shopping purchase/restock and inventory changes share a transaction; stock updates use compare-and-swap. HTTP and storage map feature values. | [#153](https://github.com/BenSuskins/family-hub/pull/153), [#164](https://github.com/BenSuskins/family-hub/pull/164), [#166](https://github.com/BenSuskins/family-hub/pull/166), [#169](https://github.com/BenSuskins/family-hub/pull/169) |
| Integrations | Calendar and recipe operations, weather, rail, departure estimates and display commute use application ports. Weather and commute use feature-owned values. | [#154](https://github.com/BenSuskins/family-hub/pull/154), [#155](https://github.com/BenSuskins/family-hub/pull/155), [#161](https://github.com/BenSuskins/family-hub/pull/161), [#167](https://github.com/BenSuskins/family-hub/pull/167), [#170](https://github.com/BenSuskins/family-hub/pull/170), [#172](https://github.com/BenSuskins/family-hub/pull/172) |
| Identity and delivery | Identity exchange, pairing, display settings, broadcasts and reminders use application operations. Pairing commits the display and token together; delivery claims commit before notification sends. Display settings use feature-owned values. | [#157](https://github.com/BenSuskins/family-hub/pull/157), [#158](https://github.com/BenSuskins/family-hub/pull/158), [#159](https://github.com/BenSuskins/family-hub/pull/159), [#173](https://github.com/BenSuskins/family-hub/pull/173) |
| Composition | Shared server and worker composition, a signal-cancelled root context, cancellation of calendar refreshes, and bounded HTTP and worker shutdown. | [#160](https://github.com/BenSuskins/family-hub/pull/160), [#168](https://github.com/BenSuskins/family-hub/pull/168) |
| Administration | User, category, token and settings operations, plus dashboard and bin operations, use application ports. | [#162](https://github.com/BenSuskins/family-hub/pull/162), [#163](https://github.com/BenSuskins/family-hub/pull/163) |

PR #173 is merged. Its Server CI test and Go and Swift CodeQL analyses passed;
the Docker job was skipped. This is evidence for that PR, not a current
production or device verification.

## Remaining work

1. **Finish feature boundaries.** Production application code for chores,
   calendar, identity and notifications still imports `internal/models`.
   Chore recurrence and overdue domain rules do too. Trace the affected callers,
   introduce feature-owned values and map HTTP, persistence and provider
   boundaries explicitly. Preserve notification ordering, retries, device
   invalidation, chore recurrence, rotation and rollback. Do not add temporary
   aliases when callers can use the owning types directly.
2. **Review time dependencies.** Some SQLite adapters use `time.Now()` or
   `CURRENT_TIMESTAMP`, including chore, display and other persistence paths.
   Distinguish storage timestamps from business decisions, then inject clocks
   where required without changing expiry or stored-data semantics. Verify
   workers retain their existing intervals.
3. **Complete the entry-point audit.** Trace every registered route and
   background operation through its application operation, domain rules,
   outbound ports and adapter tests. Include authentication, binary media and
   backup/restore paths. The image, profile and backup handlers have direct
   infrastructure capabilities; review their intended boundaries explicitly.
   Do not infer completion from package names or search results alone.
4. **Complete contract coverage.** Compare OpenAPI requests and responses with
   the real router, including authentication failures, binary responses and the
   disabled and enabled developer routes. For each migrated port, run the same
   meaningful behavioral contract against its fake and real adapter. Add tests
   for invalid transitions, legacy restoration, defensive copies, transaction
   rollback, concurrent claims, stock changes, recurrence and send ordering
   where coverage is missing. Keep existing SQLite and HTTP integration tests.
5. **Finish enforcement and verification.** Extend
   `server/internal/architecture/dependency_test.go` as each feature leaves
   shared transport models. It currently rejects adapter imports in application
   and domain code and shared models for selected migrated features; it does not
   establish that every entry point satisfies the target design. Test active
   requests and workers during shutdown and the configured deadline. Run all
   checks below after the final stage and update architecture documentation.

Use independently buildable PRs. Merge prerequisites before starting dependent
migrations. Use TDD and keep each PR focused enough to review. Make changes in a
dedicated worktree, write multi-step scratch plans under ignored `plans/`, and
update Workboard after each substantial stage. Update `docs/endpoints.md` in
the same change whenever route behavior, security or paths change.

## Validation

Run from the repository root unless a command specifies otherwise:

```sh
cd server
go test ./...
go vet ./...
go test -race ./...
RUN_SWIFT_STOCK_CONTRACT=1 go test ./internal/handlers -run '^TestInventoryStockSwiftContract$' -count=1 -v
```

Run FamilyHubKit separately from the repository root:

```sh
swift test --package-path ios/FamilyHubKit
```

The stock contract invokes the Swift client against the Go HTTP handler and may
need Swift and local network access. A passing local test is not evidence of CI,
deployment or real-device behavior. Check PR CI separately. Report unrelated
client CI failures separately from backend acceptance.

## Separate follow-ups

These known behaviors were retained for compatibility. Workboard project
**Family Hub** tracks them; review and repair them separately from the
architecture migration:

- **FH-1 — Atomic client token replacement:** a failed replacement can leave
  the previous token revoked.
- **FH-2 — First administrator setup:** concurrent initial sign-ins can both
  choose the administrator role.
- **FH-3 — Token hashes in admin responses:** review whether the token list
  should expose hashes and plan any client-compatible change.
- **FH-4 — Display scratchpad writes:** a display-token write returns HTTP 500
  because the display identity has no user ID for the SQLite foreign key.
