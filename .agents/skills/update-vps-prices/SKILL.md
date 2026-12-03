---
name: update-vps-prices
description: Use when updating VPS pricing data, running or troubleshooting vpsprices update/generate/validate commands, reviewing automated price-update diffs, or adding/modifying provider adapters in this repository.
---

# Update VPS Prices

This project uses a Go CLI to refresh `data.json`, pre-render parts of `index.html`, update README FX rates, regenerate research notes, and write an update report.

## Core facts

- Canonical data is `data.json`; the frontend is `index.html`.
- `data.json` stores prices in their **original currency** plus a `currency` field. Do not convert stored prices to USD unless intentionally migrating the schema.
- USD conversion happens in display/reporting logic. Internal fields such as `USDPrice`, `OriginalPrice`, `PlanID`, `Region`, and `SourceURL` are not serialized.
- Provider fetching is concurrent, but failures are non-fatal: failed, skipped, or manual providers retain their existing rows.
- Contabo, DigitalOcean, Hetzner, and IONOS are parsed from their public pricing pages and do not require provider tokens. Hetzner HTML is cross-checked against public pricing data embedded by the official Hetzner site to derive server-only NBG1 prices excluding IPv4.
- Many HTML providers use hardcoded plan specs with optional price extraction or fallback prices. Inspect the adapter before assuming data is fully live-scraped.

## Provider reliability quick reference

- **API/bulk-data backed:** AWS Lightsail (bulk file, but accepted monthly prices are hardcoded), Linode, Vultr.
- **HTML-assisted hardcoded catalogs:** CloudFanatic, eVPS, OVH, Scaleway, VPSMart.
- **Live HTML table extraction:** Contabo, DigitalOcean, IONOS, and Raff Technologies. Hetzner uses live HTML cross-checked with embedded public pricing data. They fail closed when pricing data cannot be parsed.
- **Static hardcoded catalogs:** Hostinger, Kamatera, Netcup, RackNerd, UpCloud. These fetch a page but ignore the response.
- **Manual:** none currently.

Treat fallback/static providers as manually maintained data, not proof that current live pricing was verified.

Provider data sources must be official public APIs, official public bulk downloads, or official public pricing pages. Do not rely on undocumented/internal/non-public APIs or private data sources. If no public API exists, prefer careful extraction from the provider's public pricing page and fail closed when the markup is ambiguous.

## Standard update workflow

1. Check the working tree first:

   ```powershell
   git status --short
   ```

   If there are existing changes, inspect them and avoid overwriting unrelated work.

2. Establish a baseline:

   ```powershell
   go vet ./...
   go run ./cmd/vpsprices validate
   go test ./...
   ```

   Windows caveat: `internal/runner/TestDataJSONByteFidelity` can fail when the working-tree `data.json` has CRLF line endings because the test compares against LF-only re-encoded JSON. Confirm line endings before treating this as a functional regression.

3. Perform a dry run:

   ```powershell
   go run ./cmd/vpsprices update --dry-run
   ```

   For one provider, use its exact display name, for example:

   ```powershell
   go run ./cmd/vpsprices update --dry-run --provider Linode
   ```

   The `--provider` flag can be repeated. Provider names are matched case-insensitively but must otherwise match the adapter's `Name()`.

4. Review dry-run logs carefully. Provider fetch or parse failures are non-fatal: the affected provider retains its existing rows. No token-related skipped status should occur for DigitalOcean or Hetzner because both now use public sources.

5. Run the real update only after the dry run is understood:

   ```powershell
   go run ./cmd/vpsprices update --report report.md
   ```

   Or for a subset:

   ```powershell
   go run ./cmd/vpsprices update --provider Linode --report report.md
   ```

6. Verify afterwards:

   ```powershell
   go run ./cmd/vpsprices validate
   go vet ./...
   go test ./...
   git diff --stat
   git diff
   ```

7. Review generated changes in:
   - `data.json`
   - `README.md` FX section
   - `index.html` pre-rendered sections
   - `sitemap.xml`
   - `research/*.md`
   - `report.md`, if requested

## Safety checks and review rules

The runner rejects a provider update when fetched data has zero/invalid specs, duplicate plan keys, zero plans, or a plan-count drop greater than 30%. Do not bypass these checks without understanding why they triggered. If a provider intentionally discontinued plans and the replacement catalog has been manually verified, use `update --allow-plan-drop` for that reviewed one-off update.

Scrutinize any report entries with price movements over 50%. Confirm them against the provider source before accepting.

If a provider fails and old rows are retained, unchanged `updated_at` values are expected.

Silent fallback is a major accuracy risk: several adapters return hardcoded fallback plans with a nil error, causing the runner to mark them `ok` and refresh `updated_at` even when no live data was extracted. When pricing accuracy matters, inspect the adapter and, if necessary, verify whether live extraction actually succeeded.

## Generated HTML boundaries

Do not manually edit content between these markers in `index.html`; regenerate it instead:

- `PRERENDERED_ALERT`
- `PRERENDERED_PROVIDERS`
- `PRERENDERED_ROWS`

Use:

```powershell
go run ./cmd/vpsprices generate
```

The update command already runs generation after writing `data.json`.

Important caveat: JavaScript `EXCHANGE_RATES` in `index.html` are hardcoded and are not rewritten by the generator. Check them when FX rates change materially.

## Adding or modifying a provider

When adding a provider, all of these may need updating:

1. Add `internal/providers/<provider>.go` implementing `model.Provider`.
2. Register it in `internal/providers/registry.go`.
3. Add cases in `getSourceType` and `getProviderSlug` in `internal/runner/runner.go`.
4. Add it to `ExpectedProviders` in `internal/validator/validator.go` if it should be required.
5. Add fixtures under `testdata/` and tests in `internal/providers/providers_test.go`.
6. Update the provider list in `README.md`.
7. Run validation, vet, and tests.

Provider adapters should normalize memory/disk to GB strings, CPU to a core-count string, and price to a two-decimal string in the original currency. Set `Currency` and as much internal metadata as practical.

## Known project pitfalls

- `VPSMart` currently lacks an explicit `getSourceType` case and is absent from `ExpectedProviders`, despite being registered and present in `data.json`.
- OVH and Scaleway are labeled as API sources in runner metadata even though their adapters scrape HTML.
- AWS downloads live bulk pricing but hardcoded monthly bundle prices effectively override the parsed hourly prices.
- Vultr currently sends no authorization header and does not handle pagination; verify live API behavior if Vultr fetching fails.
- `tools/validate` is a stale duplicate validator with hardcoded rates. Prefer `go run ./cmd/vpsprices validate`.
- Sorting in the updater uses the internal `USDPrice` field, which is zero for rows loaded from existing JSON. Do not assume `data.json` ordering alone proves true price ordering.
- CloudFanatic, eVPS, and Scaleway currently lack direct provider tests.
- Do not push, open PRs, or rewrite history unless the user explicitly asks.
