# Warehouse & Stock Testing UI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace `web/dashboard.html` with a clean, readable single-file UI to test all Warehouse and Stock backend endpoints.

**Architecture:** Single self-contained HTML file (`web/dashboard.html`) using vanilla HTML, CSS, and `fetch()` with the JWT Bearer token stored in `sessionStorage` by `web/login.html`. No changes to `cmd/server/main.go` or backend handlers.

**Tech Stack:** Vanilla HTML5, CSS3, ES2020+ JavaScript (`fetch` API), Go backend (`cmd/server/main.go`).

**Spec:** `docs/superpowers/specs/2026-12-17-warehouse-testing-ui-design.md`

## Global Constraints

- Send `Authorization: Bearer <token>` from `sessionStorage.getItem('furnilog_token')` on every `/api/*` call; redirect to `/` if token is missing or API returns `401`.
- No external CSS/JS frameworks, no build tools, no backend Go code modifications.
- Escape all user/database strings when rendering into DOM (`textContent` or `esc()` helper) to prevent XSS.
- Keep HTML/CSS/JS formatted and commented clearly so the code is easy to explain.

## Review Focus

- Paired coordinates: submitting only `latitude` without `longitude` (or vice versa) must be caught or clearly surfaced, and leaving both blank omits them so backend auto-geocodes.
- Geocode warning: `POST /api/warehouses` or `PUT /api/warehouses/:id` may return `201`/`200` with a `warning` field when geocoding fails — the UI must display that warning instead of hiding it.
- Warehouse deletion conflict (`409`): deleting a warehouse that still has stocks returns an error message; UI must show it clearly in the status banner.
- Stock adjustment (`POST /api/stocks/:id/adjust`): `delta = 0` (`422`) or insufficient stock (`409`) must show the server error without corrupting table state.
- Missing `/api/products` endpoint: Stock creation must accept a numeric `product_id` while `warehouse_id` uses a dropdown populated from `/api/warehouses`.

---

### Task 1: Implement `web/dashboard.html`

**Files:**
- Modify: `web/dashboard.html` (replace placeholder)

**Interfaces:**
- Consumes `sessionStorage` keys `furnilog_token` and `furnilog_user` set by `web/login.html`.
- Consumes REST endpoints:
  - `GET /api/warehouses?q=...&limit=100`
  - `POST /api/warehouses` (`{name, address, latitude?, longitude?}`)
  - `PUT /api/warehouses/:id` (`{name, address, latitude?, longitude?}`)
  - `DELETE /api/warehouses/:id`
  - `POST /api/warehouses/:id/geocode`
  - `GET /api/stocks?warehouse_id=...&product_id=...&limit=100`
  - `POST /api/stocks` (`{warehouse_id, product_id, quantity}`)
  - `PUT /api/stocks/:id` (`{quantity}`)
  - `POST /api/stocks/:id/adjust` (`{delta}`)
  - `DELETE /api/stocks/:id`

- [ ] **Step 1: Write `web/dashboard.html`** with:
  - Header bar showing logged-in user name/role and Logout button.
  - Status banner (`ok`, `warn`, `err`) showing HTTP status and API messages/warnings.
  - Tab switcher (`Gudang` / `Stok`).
  - **Gudang** section: search bar (`?q=`), Create/Edit form (name, address, optional lat/lng pair), table with `Geocode`, `Edit`, `Hapus` actions.
  - **Stok** section: filter bar (`warehouse_id` select, `product_id` input), Create/Edit form (`warehouse_id` select, `product_id` number, `quantity` number), table with inline `Adjust` (`delta` input + `+`/`-`/apply), `Edit`, `Hapus` actions.
  - Clean `apiFetch(path, options)` helper handling `Authorization`, JSON parsing, `204 No Content`, and `401` redirect.

- [ ] **Step 2: Verify `go test ./...` and `go build ./...`**
  Run: `go test ./...; go build ./cmd/server`
  Expected: All Go tests pass and server binary compiles cleanly.

- [ ] **Step 3: Start local server & verify `/`, `/dashboard`, `/health`**
  Check `.env` / DB availability and start the server outside sandbox (`BypassSandbox: true`) if DB is ready so the user can test on `http://localhost:8080`.
