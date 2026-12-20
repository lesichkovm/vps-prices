# Project Notes for Agents

## Overview

This repository is a static VPS price-comparison website plus a dependency-free Go CLI that refreshes the site's data.

- `index.html` is the main VPS comparison frontend. It uses Bootstrap, bootstrap-table, jQuery, and data from `data.json`.
- `self-host.html` is a manually maintained companion page listing self-hosted deployment platforms, container managers, and home-server tools. It is not generated from `data.json`.
- `data.json` is the canonical plan dataset. Prices are stored in their original currency alongside the `currency` field; they are not pre-converted to USD in the JSON.
- `cmd/vpsprices` provides `update`, `generate`, and `validate` subcommands.
- `internal/providers` contains one adapter per VPS provider. Some adapters use real APIs, but many use hardcoded plan specifications with optional HTML price extraction or fallback prices.
- `internal/runner` orchestrates concurrent provider fetches, validation safety checks, atomic writes, report generation, README FX updates, research notes, and static HTML pre-rendering.
- `internal/generator` rewrites only the marked pre-rendered sections of `index.html` and writes sitemap entries for both public pages.
- `internal/fx` fetches ECB exchange rates with a public fallback API.
- `research/` contains generated/manual provider research notes.
- `testdata/` contains offline fixtures used by provider tests.

## Common Commands

```powershell
go test ./...
go vet ./...
go run ./cmd/vpsprices validate
go run ./cmd/vpsprices update --dry-run
go run ./cmd/vpsprices update --report report.md
go run ./cmd/vpsprices update --provider Linode --report report.md
go run ./cmd/vpsprices generate
```

No provider tokens are required. DigitalOcean and Hetzner use official public pricing pages instead of authenticated provider APIs; IONOS is parsed from its public pricing page instead of using a hardcoded catalog.

## Verification Notes

- `go vet ./...` currently passes.
- `go run ./cmd/vpsprices validate` currently passes.
- On Windows with CRLF line endings in the working tree, `internal/runner/TestDataJSONByteFidelity` fails because `data.json` is compared byte-for-byte after JSON re-encoding with LF newlines. The repository blob uses LF; this is a line-ending/environment issue unless the test is intended to enforce LF checkout.
- The GitHub workflow runs `go vet ./...`, `go test ./...`, then the updater and validation before opening an automated pull request.

## Provider Adapter Conventions

When adding or changing a provider:

1. Use only official public APIs, official public bulk downloads, or official public pricing pages. Do not rely on undocumented/internal/non-public APIs or private data sources. If no public API exists, scrape the public pricing page carefully and fail closed when parsing is ambiguous.
2. Implement `model.Provider` (`Name()` and `Fetch(ctx)`).
3. Normalize memory and disk to GB strings, CPU to core-count string, and price to a two-decimal string in the original currency.
4. Set `Currency` (`usd`, `eur`, or `gbp`) and internal metadata such as `PlanID`, `OriginalPrice`, `Region`, and `SourceURL` where available.
5. Register it in `internal/providers/registry.go`.
6. Also update `getSourceType` and `getProviderSlug` in `internal/runner/runner.go`, otherwise reports/research metadata will be incomplete or use generic fallbacks.
7. Consider updating `ExpectedProviders` in `internal/validator/validator.go`.
8. Add offline fixtures in `testdata/` and tests in `internal/providers/providers_test.go`.

## Agentic Desk MCP

This repo is linked to an Agentic Desk project ("VPS Prices") via the `agentic-desk` MCP server.

- Credentials live in `.env` at the repo root (gitignored — never commit it). It contains `AGENTIC_DESK_PROJECT` (project UUID) and `AGENTIC_DESK_API_KEY`.
- To use the MCP: read that file, call `auth_login(project, api_key)` on the `agentic-desk` server to get a short-lived `token` (~56 min), then pass `token` on every subsequent call. Re-login on "unauthorized"/expiry.
- After login, call `help_get` for the live manual (entities, transitions, bootstrap steps). Call `startup_get`/`help_get(section='session')` for session instructions, active rules, and approved SOPs.
- Do not commit credentials; keep them only in that user-level config file.

## Important Caveats

- `VPSMart` is registered and present in `data.json`, but currently has no explicit `getSourceType` case and is absent from `ExpectedProviders` in `internal/validator`.
- `tools/validate` is an older duplicate validator with a stale provider list and hardcoded FX rates; prefer `go run ./cmd/vpsprices validate` unless intentionally maintaining the legacy tool.
- The update runner sorts output using the internal `USDPrice` field. Existing rows loaded from `data.json` have zero values for that internal field, so retained providers can sort before newly fetched providers even when their real prices are higher.
- The frontend has hardcoded JavaScript exchange rates in `index.html`; the generator updates visible pre-rendered content but does not appear to rewrite those JavaScript rate constants.
- `data.json` stores original-currency prices. Conversion to USD happens in display/reporting logic using the `currency` field.

## Managed Databases Page (manual maintenance)

`managed-databases.html` + `managed-databases.json` compare managed SQL database pricing. This page is **not** part of the Go updater — it is maintained manually on user request.

- Providers covered: Neon, Supabase, PlanetScale, Aiven, Crunchy Bridge, Render, Railway, MariaDB Cloud, TigerData, DigitalOcean, AWS RDS, Azure Database, Google Cloud SQL.
- Engines: PostgreSQL, MySQL, MySQL (Vitess), MariaDB.
- Each row: `provider, engine, plan, type (provisioned|serverless), vcpu, memory, storage, price, currency, price_note, source_url, updated_at`. All prices are monthly USD; hyperscalers are compute-only single-AZ on-demand rates.
- Update workflow: when the user asks for a refresh, re-check each provider's official pricing page (some support `.md` suffixes for clean markdown, e.g. `planetscale.com/pricing.md`, `aiven.io/pricing.md`), update rows and `updated_at` in `managed-databases.json`, and bump the verification date in the alert banner in `managed-databases.html`.
- Research notes: Tembo pivoted to AI agents (no longer a managed Postgres service); Xata joined ClickHouse and no longer publishes pricing — both were intentionally excluded. Aiven MySQL pricing was unconfirmed at creation time. Railway is usage-based only. Serverless plans use the price field for the minimum/plan fee with details in `price_note`.
