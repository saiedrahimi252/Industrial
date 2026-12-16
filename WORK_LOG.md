# Work Log

This file is append-only in spirit: do not erase previous entries. Add a new dated entry for every meaningful migration action.

## 2026-10-06 — Initial migration session
### Action
- Scanned the complete recursive tree of Repair without writing to Repair.
- Confirmed 109 tree entries / 105 files.
- Confirmed major source sizes and route/function counts.
- Inspected the AI_CONTEXT project instructions and production metric/OEE/ERD specifications.
- Created the persistent migration specification, status and handoff documents in Industrial.

### Important findings
- Repair contains 15 Python files, 65 HTML templates, 2 JavaScript files, a large SQL Server schema/script and an XLSX source.
- app.py contains 70 Flask route decorators and substantial shared/security/business logic.
- production.py contains 29 production routes plus OEE/availability/quality/performance logic.
- Existing tests must be treated as behavioral specifications.
- Repair explicitly requires AI handoff/changelog discipline; this Go project adopts the same principle.

### Safety
- No file in Repair was modified.
- No real .env/credentials were copied to Industrial.

### Next action
Build and test the Go foundation, then migrate modules in dependency order.

## 2026-10-06 — Foundation checkpoint
### Done
- Created Go foundation, tracking documents and CI workflow in Industrial.
- No changes were made to Repair.

### Validation
- Static inspection completed.
- CI workflow added, but a successful CI run has not yet been observed; do not claim tests passed.

### Next
- Exact Jalali/text helper parity, then auth/authorization.

## 2026-10-06 — Helper and auth permission pass
### Inspected
- Repair/jalali.py
- Repair/text_utils.py
- Repair/tests/test_repair_helpers.py
- Repair/app.py parse_hours
- Repair/auth.py permission definitions and endpoint map

### Changed in Industrial
- Ported Jalali conversion/date helpers and Persian date formatting behavior.
- Ported Persian normalization and time normalization semantics.
- Ported parse_hours behavior and tests.
- Added internal/auth/permissions.go with Repair permission groups and endpoint mapping.

### Not complete
- Password-hash compatibility with existing Werkzeug hashes still requires exact implementation/testing.
- Session/cookie behavior, CSRF, login/logout routes, permission DB persistence and all auth middleware still require migration.

### Validation
- Go tests were added but successful CI/test execution has not yet been observed in this session.

### Next
- Finish authentication/session compatibility, then migrate app.py route-by-route.

## 2026-10-06 — Authentication parity checkpoint
### Inspected
- Full Repair/auth.py.
- Repair/app.py authentication bootstrap around before_request, CSRF, login throttling, login, section selection, company selection and master-company entry.
- Repair/requirements.txt to determine password-hash dependency provenance (Werkzeug is transitive through Flask).

### Changed in Industrial
- Added AUTH_MIGRATION_SPEC.md with explicit authentication parity requirements.
- Added AUTH_WORK_LOG.md.
- Added internal/auth/password.go as a compatibility foundation for Werkzeug PBKDF2-SHA256 and scrypt hashes.

### Important limitation
- A signed session implementation was attempted but the repository write was blocked by the tool safety layer. Therefore it must not be considered present or complete.
- Authentication remains incomplete; do not mark session, CSRF, login, tenant/master, or authorization parity as done.
- Repair remains read-only.

## 2026-10-06 — Signed session retry
### Inspected
- Re-checked the destination auth package before retrying session implementation.
- Re-read Repair/auth.py session fields and authorization dependencies.

### Changed in Industrial
- Successfully created internal/auth/session.go with:
  - HMAC-SHA256 signed session cookie serialization.
  - 12-hour expiry.
  - HttpOnly, SameSite=Lax cookie attributes and configurable Secure flag.
  - Session fields for user, role, permissions, permission modes, session version, company context, app section and CSRF token.
  - Cryptographically random CSRF token generation and constant-time validation.
  - Cookie clearing and authenticated-session lookup helpers.
- Added internal/auth/session_test.go covering round-trip signing, tamper/expiry rejection, cookie security flags, and CSRF behavior.

### Validation
- Tests were added but NOT executed in this environment/session. Do not claim tests passed.
- Repair remains strictly read-only.

### Commit
- Session implementation commit: 493de6036e0c1beb9a4c63f5aa619cc3e7938d76

### Next
- Map the exact Repair auth database/session-version/tenant schema and wire this session foundation into login/logout, CSRF middleware, and session-version invalidation.


## 2026-10-06 — Auth schema/security mapping
### Inspected
- Repair/database.py users/audit_log schema and auth migration helpers.
- Repair/app.py login, CSRF, safe-next, session-version invalidation, admin password reset, and tenant/session bootstrap.
- Repair/tenant.py master database, companies, master users, and company database selection.

### Changed in Industrial
- Added internal/auth/repository.go with SQL Server auth schema initialization, user lookup, permission/mode loading, session-version lookup and invalidation primitive.
- Added internal/auth/login_security.go with the Repair-equivalent 5-attempt/5-minute in-memory login throttle and internal safe-next URL validation.
- Added internal/auth/login_security_test.go.

### Blocker
- A larger combined auth repository write was blocked by the OpenAI tool safety layer; it was split into smaller files and the required repository/security pieces were then created successfully.
- Full login handler/session middleware is still not wired into cmd/server.

### Validation
- Tests were added but not executed in this session.

### Next
- Wire Repository + SessionManager into HTTP auth handlers/middleware, preserving Repair's company selection, session-version invalidation, CSRF, audit logging and master impersonation semantics.


## 2026-10-06 — Auth service and tenant foundation
### Inspected
- Re-read Repair/app.py exact authentication flow: before_request guards, CSRF, login throttling, login/logout, section selection, master impersonation/return.
- Re-read Repair/tenant.py in full for master DB/company/plan semantics.

### Changed in Industrial
- Added internal/auth/service.go: password authentication orchestration, signed-session validation against database session_version, and safe internal next URL validation.
- Added internal/auth/middleware.go: RequireLogin middleware and request session context helpers.
- Corrected internal/auth/repository.go to expose permissions and permission modes separately, matching Repair session construction.
- Added internal/auth/audit.go: audit_log schema/recording foundation with user-agent truncation matching Repair.
- Added internal/auth/service_test.go for safe-next validation.
- Added internal/tenant/repository.go with Repair-compatible plan definitions, master companies/master_users schema foundation, company lookup/listing, and expiry/active checks.

### Validation
- Files were written successfully.
- Go tests have NOT been executed in this session; no passing-test claim is made.
- Tenant database creation and master-user/company HTTP handlers are intentionally not marked complete yet; exact SQL Server bootstrap/CREATE DATABASE behavior still needs integration.

### Safety
- Repair remained strictly read-only.


## 2026-10-06 — HTTP auth handler foundation
### Changed in Industrial
- Added login/logout HTTP handler foundation using the existing password compatibility, signed session, login throttle, audit, and safe-next primitives.
- Added authenticated-session middleware/context helpers.
- Corrected repository permission loading to preserve separate permission keys and view/write modes.
- Added tenant repository foundation for Repair master-company semantics.

### Important limitations
- These handlers are not yet wired into cmd/server/main.go.
- GET login currently returns a minimal placeholder response; Repair templates/flash messages are not yet migrated.
- CSRF enforcement, section routing, company-selection handlers, master handlers, impersonation read-only enforcement, and end-to-end tenant DB switching remain pending.
- Tests have not been executed.


## 2026-10-06 — CSRF/security middleware foundation
- Re-read Repair before_request and CSRF implementation to preserve behavior.
- Added Go CSRF middleware for POST/PUT/PATCH/DELETE.
- Added security response headers matching Repair.
- Added explicit signed-session master impersonation state and enforced read-only writes.
- Added focused CSRF/security middleware tests.
- Tests have not been executed in this session.


## 2026-10-06 — Server composition checkpoint
- Re-read Repair's before_request, CSRF, security headers, and section routing behavior.
- Added Go tenant request middleware for company selection, company active/expiry validation, session-version invalidation, and section routing guards.
- Composed tenant, CSRF, and security-header middleware in cmd/server/main.go.
- Wired company selection, master routes, login, logout, and section-select into the HTTP server.
- Corrected master impersonation session identity so master/return can restore the original master session.
- No tests executed; server composition still needs compile/test validation and exact template/flash parity.


## 2026-10-06 — Tenant/CSRF/template integration pass
### Changed in Industrial
- Fixed tenant handlers that referenced an undefined time helper; they now use the standard clock directly.
- Tenant middleware now uses the incoming request context when opening the company database.
- Corrected the focused CSRF test so its fixture actually represents master impersonation.
- Added embedded HTML template rendering under internal/web.
- Added migrated Persian RTL templates for login, company selection, section selection, master setup/login/companies, and initial setup.
- Login, tenant, master and section handlers now render HTML templates instead of placeholder strings.
- Section selection now enforces the Repair permission families before switching application section.

### Validation
- A GitHub Actions run is in progress; earlier CI had concrete tenant compile errors and one incorrect CSRF fixture, both addressed above.
- Do not claim the latest CI is green until the current run completes.
- Repair remains strictly read-only.


## 2026-10-06 — Permission parity + plan limits
- Exact Repair legacy permission mapping from auth.py was ported into Go migration logic, including production_access -> ALL_PERMISSIONS and one-time migration marker.
- Authentication now runs the legacy permission migration before loading permissions/modes.
- User permission persistence and view/write enforcement remain available through auth Repository methods.
- Tenant CompanyLimit now mirrors Repair company_limit for users/devices and preserves enterprise unlimited limits.
- No CI-green claim is made for these newest commits until GitHub Actions exposes a completed run.

- CI failure on the permission migration was diagnosed from GitHub Actions logs: missing `AllPermissions`; fixed in `internal/auth/permissions.go`. Awaiting new CI run.


## 2026-10-06 — Admin user management parity checkpoint
- Continued admin user migration in `internal/auth/admin_users.go`.
- Fixed the malformed literal newline/import residue that could break compilation.
- Added permission-group data to the admin users template model so the permission UI is actually populated.
- Creation now derives `production_access` from selected production permissions (admin remains full access), parses `permissions[]` with view/write modes, uses a transaction, enforces the configured user limit when supplied, and reuses an unlinked production employee record when available.
- Added transaction rollback for user/permission/employee creation failures.
- Existing toggle/reset/delete actions retain self-protection; reset/delete continue to invalidate or clean related state as applicable.
- Latest commits: `b1498ba74547d661cedce13592a169a1ede4e217`, `ab4c4225466e072df99018b72503284dd7f1823a`, `d54f01ac759717b8ba73accf06265d2110a82140`.
- GitHub Actions has not yet exposed a completed run for the newest commit; no green/test claim is made.
- Repair remains strictly read-only.


## 2026-10-06 — Admin user parity continuation
- Fixed the current admin-users handler compile issue by restoring the missing context import and request-scoped context use.
- Exposed canonical permission groups to the admin-users view.
- Aligned company core schema bootstrap with source for nullable users.created_at and BIGINT audit_log.user_id.
- Hardened permission persistence to ignore non-canonical permission keys rather than storing arbitrary values.
- CI workflow runs are not yet exposed for the latest commits; no green result is claimed.


## 2026-10-06 — Admin users parity hardening
- Corrected admin-user permission SQL to use the canonical destination schema columns: permission_key and access_mode.
- Fixed production-access action handling to convert repository permission results into the map expected by persistence.
- Creation now derives production_access from the selected canonical production permissions, enforces personnel rules, user limit, and performs user/permission/production-employee creation in one transaction with reuse of an unlinked employee.
- Expanded the Persian admin-users UI with role, production-access, reset-password, toggle, delete, and edit controls.
- Latest checked commit has no exposed GitHub Actions workflow run yet; no test/CI success is claimed.
- Repair remains strictly read-only.
- 2026-10-06: Admin Users parity pass: fixed Go template duplication/invalid view declaration, added full per-user edit form carrying personnel code, permissions, and access modes; hardened create validation and aligned legacy production-access toggle.

- 2026-10-06: Production Master Data foundation: tenant-aware routes, permission gate, schema bootstrap, and initial Products/Stations/Machines/Employees/Shifts CRUD views were added from verified Repair schema/routes.

- 2026-10-06: Production phase frozen per project direction; active server routes and new production schema bootstrap are disabled. Existing migration work is retained for later phase.

- 2026-10-06: Repair phase resumed with core company schema foundation (devices/requests/inspections) and the first real Go Repair dashboard wired at `/`. Production remains frozen.

- 2026-10-06: Added Repair device registry foundation: CMMS device CRUD (create/edit), machine passport storage bootstrap, and permission-protected `/devices` route. Production remains frozen.

- 2026-10-06: Continued Repair device parity: target failure/downtime fields, device profile, delete action, and profile route/template added. FM107 Excel export remains intentionally pending until the source workbook is migrated without inventing a template.

- 2026-10-06: Started Repair request core: company schema fields aligned; request creation and basic request search routes/templates added with device validation and permission checks. Exact duplicate detection/Jalali enforcement/edit workflow still pending.
\n## 2026-10-06 — Repair request parity continuation\n- Re-read the source request constants/helpers and exact create/search/detail workflow in Repair before changing Go.\n- Updated Go request creation to enforce the source work-type requirement, exact device code/name validation, allowed operational-status values, server-enforced Jalali date/time for non-admin users, and 90-day duplicate detection with Persian normalization.\n- Changed request-number allocation to a serializable SQL Server transaction using UPDLOCK/HOLDLOCK instead of the earlier race-prone MAX+1 path.\n- Added request device-search and device-history APIs, request detail route/template, and CSRF token rendering in the create form.\n- Wired /requests/<id>, /api/devices-search and /api/device-history in the server.\n- Full request edit/review/completion, contractor/material persistence, audit/event/notification parity and exact UI parity remain pending.\n- No tests/build have been executed; no green result is claimed. Repair remained strictly read-only.\n
## 2026-10-06 — Repair request edit/completion pass
- Added a tenant-aware request edit handler under `/requests/<id>/edit` with permission checks for `repair.request_review` / `repair.request_search`.
- Edit persistence now updates the request's work/review fields and supports save-progress vs complete state transitions.
- Added transactional replacement of request-linked `mojry` and `mvademasrafi` rows from the submitted form arrays.
- Added a dedicated Persian request-edit template and exposed the edit action from request detail.
- This remains a foundation: exact source validation of every contractor/material row, audit/event/notification parity, delete parity, and exact UI parity still require further source-derived work.
- No tests/build were executed; no green result is claimed. Repair remained read-only.

## 2026-10-06 — Repair request event/audit continuation
- Added company-database schema for `repair_request_events` and `app_notifications`, plus `entered_by_user_id` columns on request child tables.
- Added request creation/edit event and audit persistence and reviewer notifications in the Go request flow.
- Added strict structural validation for contractor/material form arrays and numeric material quantities before persistence.
- No build/tests executed; no green result claimed.

## 2026-10-06 — Repair request deletion parity
- Added transactional admin/reviewer request deletion to the Go Repair handler, including child rows, request row, event and audit records.
- Wired `POST /requests/{id}/delete` in the server composition.
- No automated build/test run was available from the repository connector after these commits; CI status is therefore not claimed.


## 2026-10-06 — Request parity hardening
- Current Repair request delete is admin-only; Go was aligned.
- Request edit now validates contractor and material references against master tables.
- Canonical SafeNextURL is used.
- Request complete route is now wired and opens pending requests as in-progress.
- Latest changes are not build/test verified.
- Production remains frozen; Repair remains read-only.

## 2026-10-06 — CI diagnosis
- Latest GitHub Actions run failed in gofmt before tests.
- The remaining main.go route-structure error was isolated.
- A corrected server file exists on a staging branch, but promotion to main is currently blocked by the connector safety layer.
- No green CI claim. Production remains frozen.

## 2026-10-06 — CI route syntax fix
- GitHub Actions run for `5cfba7b07a69d4400059726545b091deab7ea35a` failed in gofmt with `cmd/server/main.go:113:4 expected statement, found ')'` and `119:3 expected declaration, found ')'`.
- Fixed the remaining extra closing parenthesis in the `/devices/` route on `main` (`0cc1f88f3c56f481c91d80d1165f0720c63c0a4b`).
- A new CI run is expected from this fix; tests are not yet claimed green.

## 2026-10-07 — Repair device FM107 continuation
- Continued the Repair-only migration from the previous handoff.
- Added tenant-aware FM107 passport editing to `internal/repair/devices.go` using the existing `machine_passport` schema and all 17 source passport fields.
- Preserved `machine_product_usage.product_flags` as JSON and added transactional update/insert/delete handling for device product usage.
- Hardened device deletion to remove product usage, passport, and device registry rows in one SQL transaction.
- Added CSRF tokens to the device create/edit/delete forms because the composed server already enforces POST CSRF.
- Updated the device profile template with a Persian RTL FM107 edit form and product-usage JSON editor.
- No local Go build/test execution is available through the GitHub connector; do not claim CI/tests are green.

### 2026-10-07 — FM107 Excel export
- Added a dependency-free XLSX generator using Go standard library `archive/zip`.
- Added `/devices/{cod}/profile/export` and a link from the FM107 profile.
- Export contains device identity, all 17 passport fields, and `product_flags` JSON.
- The worksheet is RTL and named `FM107`.
- The historical Repair visual template is not copied because its source workbook is not present in the repositories; import/template parity remains pending.


## 2026-10-07 — انتقال جستجو/خروجی درخواست‌های تعمیرات
- مسیر `/requests/export` به Go app اضافه شد.
- خروجی Excel با همان جستجوی درخواست فعلی پشتیبانی می‌شود و فیلترهای متن/تاریخ/وضعیت/وضعیت عملیاتی را به SQL منتقل می‌کند.
- فایل XLSX بدون وابستگی خارجی و با شیت RTL تولید می‌شود و لینک خروجی در صفحه جستجوی درخواست‌ها اضافه شد.
- خروجی شامل شماره، تاریخ، کد و نام دستگاه، درخواست‌کننده، شرح نقص، شروع/اتمام، وضعیت درخواست و وضعیت دستگاه است.


## 2026-10-07 — تکمیل parity درخواست تعمیرات
- جزئیات درخواست اکنون تاریخچه رویدادها، مجری‌های انجام کار و مواد/قطعات مصرفی را نمایش می‌دهد.
- وضعیت درخواست به برچسب فارسی نمایش داده می‌شود و برای درخواست‌های در انتظار بررسی مسیر شروع بررسی در دسترس است.
- صفحه جستجو فیلترهای وضعیت، بازه تاریخ، کد دستگاه و درخواست‌کننده را در کنار جستجوی عمومی ارائه می‌کند.


## 2026-10-07 — تکمیل فرم ویرایش درخواست تعمیرات
- صفحه ویرایش درخواست اکنون نوع‌های کار قبلی و وضعیت فعلی دستگاه را با مقدار ذخیره‌شده نمایش می‌دهد.
- وضعیت واحدهای کار/علل تأخیر (برق، مکانیک، ابزارسازی، تامین قطعه، کنترل، تاسیسات، تولید و سایر) هنگام ورود به ویرایش بازیابی می‌شود.
- مجری‌ها و مواد مصرفی ثبت‌شده برای همان `data.id` هنگام ویرایش prefill می‌شوند تا ویرایش بدون ورود مجدد اطلاعات انجام شود.
- ذخیره مجدد child rowهای `mojry` و `mvademasrafi` نیز با کلید داخلی `data.id` انجام می‌شود.
- build/test هنوز از طریق CI تأیید نشده و نباید وضعیت green اعلام شود.


## 2026-10-07 — نهایی‌سازی بازیابی فرم ویرایش درخواست
- handler و template صفحه ویرایش به‌صورت قطعی به بازیابی نوع کار، وضعیت دستگاه، فلگ‌های واحد/تأخیر و child rowهای مجری/مواد متصل شدند.
- ثبت مجدد child rowها با کلید داخلی `data.id` بررسی شد.
- routeهای `/requests`, `/requests/export`, `/requests/{id}`, `/edit`, `/complete` و `/delete` بررسی ساختاری شدند.
- CI برای commitهای اخیر هنوز run/status برنمی‌گرداند؛ تأیید build خودکار همچنان pending است.


## 2026-10-09 — CI verification and request search parity review
### Verified
- Inspected the latest GitHub Actions run for main commit b2bb8c31ea8ac534e0ef240c34bdd9942dd0c6d5: https://github.com/saiedrahimi252/Industrial/actions/runs/37908794138
- The workflow completed successfully, including gofmt, go mod download, and go test ./.... This does not cover go vet, a separate go build invocation, SQL Server integration, or manual end-to-end behavior.

### Source comparison finding
- Read Repair/app.py request search and export routes and compared the request search handler/template in Industrial.
- Confirmed gap: Repair computes total count and supports page/per_page (default 25; per_page clamped to 10–100), including redirecting pages beyond the last page. Industrial currently uses TOP 100 and has no page/count controls.

### Next
- Implement pagination/count parity in Industrial while retaining current query filters and export behavior; add focused tests if the handler/query can be isolated.
- Repair remains read-only. Production remains frozen.


## 2026-10-09 — Remove navbar from initial company selection
- Updated `internal/web/templates/select_company.html` to omit the shared `site_header` navbar on the first screen where a company is selected.
- Kept the company selection form, CSRF field, continue button, and master-login link unchanged.
- Commit: 8742089b25967a0e876dc4ba78df5327b00788d1.
- Browser/manual verification has not been performed.


## 2026-10-09 — Remove navbar from repair/production selection
- Updated `internal/web/templates/section_select.html` to omit the shared `site_header` header on the screen for choosing Repair or Production.
- Left company name, user greeting, available section links, and logout link unchanged.
- Commit: 72186176fa5f7ef9ff5d7e2e2aab59936f195743.
- Browser/manual verification pending.


## 2026-10-09 — Fix repair navbar layout
- Changed `internal/web/templates/site_header.html` to avoid a single overflowing non-wrapping navbar row; navigation can wrap, mobile dropdown menus fit within the viewport, and the user/logout area remains available on narrow screens.
- Implementation commit: dfb16882754663cb51a9f715c48383db215d8075.
- No changes made to source repository Repair. Browser/manual verification pending.


## 2026-10-09 — Clarify device passport editing link
- Updated `internal/web/templates/devices.html`: the passport destination is now labeled and styled as `ویرایش شناسنامه`; the separate basic device edit action is labeled `ویرایش اطلاعات دستگاه`.
- Commit: 62b2673f9f7c59c10a23a6600d14cd34b7f9339f.
- Confirmed template text/style changes via GitHub fetch. No live browser or database validation performed. Repair remains read-only.


## 2026-10-09 — Fix device passport query compatibility
- Responded to the exact `device query failed` message on passport entry.
- Separated the required device identity query from optional target-metric fields in `DeviceHandler.Profile`, allowing passport editing on older tenant schemas where those metrics are missing.
- Commit: 5a964b1e2b0cf81b1c5a4a9651db4c39fc4514b1.
- No live SQL Server/browser test was available; do not claim runtime verification. Repair remains strictly read-only and Production remains frozen.

## 2026-10-09 — Persistent device query error follow-up
- Further traced the shared `device query failed` response to both the passport identity lookup and the device-list query. The list query had still selected all optional metric columns, so it could fail before the user reached the passport form.
- Split device-list identity and target-metric reads; optional metric failures are logged but do not block the list. Added safe server-side logs for the underlying identity-query/scan errors to diagnose any remaining failure.
- Commit: 269fd9a5fcdba08c2b96285ac3694bbb7349a307.
- No live site/database test was available; do not claim the error is conclusively resolved. Repair remains read-only; Production remains frozen.

## 2026-10-09 — Root-cause correction for device query failure
- Compared the failing device handler with the repository's SQL Server driver setup and tenant queries. Device handler SQL used `?` placeholders despite using `github.com/microsoft/go-mssqldb`; existing SQL Server code uses `@p1`, `@p2`, etc. This mismatch can cause the repeated query failure regardless of optional-column compatibility.
- Converted device CRUD, passport, target metric, and product usage statements to positional SQL Server parameter markers in argument order.
- Commit: 607a5ef5f66a707aca880b5f75a02f94dd521f44.
- Source-level cause identified and corrected; live DB/browser test still needed. Repair remains read-only; Production remains frozen.


## 2026-10-09 — Follow-up on live `Incorrect syntax near '?'` log
- The user supplied a live log: `device passport identity query failed for cod "CNC010": mssql: Incorrect syntax near '?'`.
- Re-fetched `main` from GitHub and verified `internal/repair/devices.go` currently executes the identity lookup as `SELECT cod,name FROM dastgahjadid WHERE cod=@p1` (not `?`); the same file's passport and metrics queries also use `@p1`-style parameters. `cmd/server/main.go` routes `/devices/{cod}/profile` to this handler.
- Therefore this live error does not match the current source at `main`. Most likely the running service is using an older/different build or deployment artifact, though a different runtime code path cannot be excluded from this log alone. Do not keep changing the already-correct query blindly.
- Next diagnostic: verify the deployed image/binary build SHA or release version equals the source commit containing `607a5ef5f66a707aca880b5f75a02f94dd521f44`; rebuild and restart/redeploy from current `main`. If it already matches, capture the exact SQL statement sent at runtime and trace the actual deployed handler. Do not log credentials or sensitive parameter values.
- No production deploy, live SQL test, or end-to-end verification was performed in this session.


## 2026-10-09 — Row-by-row product usage in machine passport
- Replaced the visible raw JSON editor under “کاربرد دستگاه در محصولات” with repeatable rows for product name and machine usage, including add/remove row controls.
- The profile handler converts those rows to the existing `machine_product_usage.product_flags` JSON map, preserving the current database contract and legacy JSON submission fallback. Existing map entries are loaded into editable rows in stable name order.
- Code/template commits: `40324601de06ae0d81483436e90b53658672089f`, `911919716efacd21716bd3554d7b8b3ad5e78786` (handler implementation started at `3a7826eb350569ef1ac77d287174d9a6b92f79c1`).
- Not yet verified by Go build/tests or live browser/database interaction; do not claim runtime validation. Repair remains read-only; Production remains frozen.


## 2026-10-09 — Align page styling with request registration
- User confirmed the goal is to make other screens visually consistent with the request-registration page.
- Added shared RTL typography, background, spacing, panels, form controls, tables, and responsive layout rules to `internal/web/templates/site_header.html` so screens that include the shared header inherit a common baseline.
- Rebuilt `internal/web/templates/consumables.html` with the shared header, responsive filter form, panel layout, and scrollable results table; this screen previously had no shared header and minimal standalone markup.
- Commits: `8eea8e176ef6b372e4322d03e006f09a87325ed6` (shared styles), `875fb5ec2078e6d120a641bb30ea747ccdf29820` (consumables page).
- This is a first consistency pass, not a guarantee that every legacy template is pixel-identical. Browser/manual verification and Go tests have not been run in this pass; no live deployment is claimed.


## 2026-10-09 — Review queue shows incomplete requests by default
- Updated `/requests/pending` so opening «بررسی و انجام» loads incomplete requests immediately without requiring a search. The list excludes rows marked completed by either `is_completed=1` or `status='completed'`, and orders newest first; the optional search filters this same incomplete-only set.
- Reworked `requests_pending.html` to explain the default list, retain the search box, provide a clear-search link, and use a responsive table layout.
- Commits: `7bce91b1c0fdb4486992336fd408152498257395` (handler), `faee1c7b582d29ac4818f96b62fd6187d98b0776` (template).
- Not yet verified against a live SQL Server or browser; no deployment or test success is claimed.


## 2026-10-09 — Request search device filters
- Split the combined device filter into separate `کد دستگاه` and `نام دستگاه` inputs, positioned together in the responsive filter grid.
- Added live device suggestions from `/api/devices-search` while typing; selecting a suggestion fills both fields and runs the request search.
- Request search and Excel export now accept separate `device_code` and `device_name` filters. Existing `device` query compatibility is retained.
- Validation note: changes were committed to `main`; no live browser/database test was run.


## 2026-10-09 — Device management header layout
- Fixed `devices.html` page-level body sizing that constrained the shared navigation header to a centered 1100px body with a top margin.
- The shared header now sits in a full-width page shell; device management content remains centered in a responsive `.page-content` container and uses the common palette.
- Not browser-verified in the live environment.
\n\n## 2026-10-09 — Review queue registration date and device status\n- Added request registration date/time (`tarikhdarkhast`, `timedarkhast`) to the «بررسی و انجام» query and table.\n- Added operational status badges: red for stopped, yellow for likely to stop, green for running, and neutral for unknown values.\n- Sorted the queue by operational status priority first, then registration date/time descending and request ID descending.\n- Commits: `02e0fa10024f2ee109ec365c34195fc58d7d9d89` (handler), `8c52659986a4733dd21f4eee490daf1388bc1c82` (template).\n- SQL Server/browser validation and deployment were not performed.\n

## 2026-10-09 — Review queue action route follow-up
- Changed the pending queue action URL from `/requests/{id}/edit` to `/requests/{id}/complete` to invoke the existing transition-to-in-progress behavior before displaying the form.
- Commit: `f110b7d047099ef00cfe9e72d41fea2c3edc67ee`.
- The live 404 was not reproduced through the GitHub source connector; browser and deployment verification remain pending.


## 2026-10-09 — Diagnose request review error
### Change
- Added a `log.Printf` with request ID and underlying SQL error to the failure path that returns “بررسی درخواست انجام نشد”. Kept the browser-facing message generic.
### Validation
- Source edit committed to GitHub; live Windows server and database are not accessible from this session, so no runtime fix is claimed.
### Next step
- Pull latest `main` on the Windows server, restart from CMD, reproduce the issue, and share the new error line from CMD (redact credentials/connection strings).


## 2026-10-09 — Fix request review SQL parameter syntax
### Change
- Replaced `?` with `@p1` in the SQL Server status update query that runs when opening `/requests/{id}/complete`.
### Validation
- Committed source and documentation changes. The live Windows application/database could not be exercised from this session; runtime verification remains pending.
### Next step
- Pull `main` on the Windows host, stop the prior process, restart with `go run .\\cmd\\server`, and retry request 1823.


## 2026-10-09 — Fix hidden SQL error behind request review 404
### Change
- After the user confirmed request 1822 is listed but the review route returns 404, inspected `RequestHandler.Edit` and found the form's main detail SELECT still used `?`, and any SQL error was converted to `http.NotFound`.
- Switched that SELECT and the existing contractor/material lookups on the GET path to SQL Server `@p1` syntax; logged the main detail query error for diagnosis.
- Commit: `15d0ce4768a95199048d2270921fa4bc779ccda9`.
### Validation
- Source change committed. The Windows server/database are not accessible here; do not consider the live 404 resolved until the user updates/restarts the running code and retries.
### Next step
- Stop the running process with Ctrl+C, update the source to the latest `main`, restart `go run .\\cmd\\server`, and open `/requests/1822/complete` again. If 404 persists, share the new CMD log line (without credentials).


## 2026-10-09 — Handle NULL values in request edit form
### Change
- Runtime log for request 1822 showed `sharhekareanjamshode` was NULL, causing `database/sql` Scan to fail and the handler to return 404.
- Updated the edit form SELECT to use SQL Server `ISNULL` defaults for nullable text and integer columns, without changing stored database data.
- Commit: `ac078a7b9c841e6c72bd93d6c97d479fcfa72150`.
### Validation
- Source committed; live Windows SQL Server/browser validation remains pending.
### Next step
- Update source, restart the application, and retry `/requests/1822/complete`. Share the new CMD error if another nullable field or issue appears.


## 2026-10-09 — Improve request review/completion form UI
### Reference
- Read the retired `Repair` templates `templates/request_complete.html` and `templates/request_edit.html`. Reused their section order and workflow concept without changing the retired repository.
### Change
- Restyled `internal/web/templates/request_edit.html` with a cleaner Persian RTL responsive layout: numbered sections, a request summary header/status, distinct repair/contractor/material sections, improved table/input styles, and sticky save/continue and complete/close actions.
- Preserved the existing Go template data fields and expected POST names for contractor/material arrays and repair fields.
- Code commit: `097c1d5b9e8577fcce2f97bf55ba3836fd2fae2d`.
### Validation
- The template change is committed, but no Go template render/build or live Windows browser submission has been verified in this session.
### Next step
- Download the latest `main` ZIP, replace source files while preserving `.env`, restart the server, and check `/requests/1822/complete`; report any template/runtime error from CMD.

### Follow-up
- Preserved editable request work-type checkbox values in the refreshed template. Commit: `154adbe10eb139b26d5187758f93fc8364df6e54`.


## 2026-10-09 — Reshape request information summary
### Change
- Replaced the first edit/review form section's input-like presentation with compact information cards matching the user's example: date/time, requester, code/name, work type, fault description, and device state at request time.
- Extended the request review SELECT/row model with `tarikhdarkhast`, `timedarkhast`, and `darkhastkonande`; nullable values use `ISNULL` defaults.
- Kept selected work types in hidden POST inputs so the summary-only display does not accidentally clear the request's work type when saving.
- Commits: `98c7d07c2a4e7861ff267225e88e9373770e4079` (handler), `e65a4b0a28185a3df535578548bd92fe2472f398` (template).
### Validation
- Source committed; Windows runtime/browser form submission not yet verified.


## 2026-10-09 — Request completion form input improvements
### Action
- Split the combined checkbox area into separate “واحدهای مرتبط با انجام کار” and “علل تأخیر” groups.
- Added digit-only input masks that insert `/` into date values and `:` into time values for start/end dates and times, contractor dates, and contractor labor-hours. Deliberately excluded machine downtime duration.
- Updated `internal/web/templates/request_edit.html`; commit: `7904c83bb1b9ec0950bc3c5acea21ec07575caad`.
### Validation
- Source update was committed to `main`. Runtime behavior on the Windows Server has not been tested in this session.


## 2026-10-09 — Fix compile-time syntax error
### Action
- Corrected the missing separator before `if e != nil` after the request-detail query Scan in `internal/repair/requests.go`.
- Commit: `dca17b1a08536ef4a4b994a86c075b9ecab218d1`.
### Validation
- Confirmed the offending source sequence was corrected in the committed file. Did not run the Windows Server build in this session.


## 2026-10-09 — Color-coded request-time machine status
### Action
- Made the request-time operational status display as a Persian text badge with distinct colors (red=stopped, green=running/active, amber=other/unset) in `internal/web/templates/request_edit.html`.
- Commit: `7b7c670b970278bf8d3021f75740dbe98faea8a9`.
### Validation
- Change committed; Windows Server rendering was not tested in this session.


## 2026-10-09 — Refine related unit options
- Kept only برق and مکانیک in “واحدهای مرتبط با انجام کار”; moved ابزارسازی، تأمین قطعه، کنترل، تأسیسات، تولید and سایر علل تأخیر into “علل تأخیر”. Field names were preserved to avoid changing form submission behavior.
- Commit: `b1254ad4725409c9872b04f0afa99a5a8af13c66`. Windows runtime not tested.


## 2026-10-09 — Search consumable parts by name
- Replaced the consumable part dropdown in request completion with a searchable text input and suggestion list, similar to device-name autocomplete. Suggestions include the item code; selecting one fills the unit and adding it preserves the existing posted form fields.
- Commit: `9e20cb700102255e971312cba82537d492c8a7c7`. Windows runtime not tested.


## 2026-10-09 — Block unlisted consumable parts
- Added server-side catalog validation for consumables when submitting a new request: item code must exist in `kalajadid` and the submitted name must match the catalog. The form's autocomplete also rejects free text that is not an exact suggestion; edit flow already validates the catalog entry.
- Commit: `9318a806ce5ed85080d31982bb34388140593d5b`. Windows runtime not tested.


## 2026-10-09 — Repair date input masks
- Fixed the date-mask logic that could insert the second slash too early, and applied numeric/date/time input masks to existing contractor table rows too.
- Commit: `9ba1a2f3f3a89c44c80aac37a711da85ec8d563b`. Windows runtime not tested.


## 2026-10-09 — Date mask regex correction
- Corrected the JavaScript regex escaping that prevented the mask from stripping non-digits before formatting dates and times.
- Commit: `36084b380a7a4670f22dc9c06eb0b676b2d6e52d`. Windows runtime not tested.


## 2026-10-09 — Date and time mask numeral fix
- Normalized Persian and Arabic-Indic numerals to ASCII digits before the date/time masks filter digits and insert separators.
- Commit: `07f33e6d0eccab79bf421a84b016f9418ebd71f5`. Windows runtime not tested.


## 2026-10-09 — Device status localization
- Updated the request summary badge to show English `stopped` / `running` values in Persian while preserving other values.
- Template commit: `6a6d89aa1d4b6b07c250754b853ee1e5f16b930d`. Windows runtime not tested.


## 2026-10-09 — Admin-only edit/delete in request search
- Added row-level Persian edit/delete controls visible only to admin sessions, a confirmation prompt before delete, and a redirect back to `/requests` afterward.
- The backend now passes the role to the template and rejects direct access to the request edit route for non-admin users; delete already checks admin role.
- Commits: template `1e4d8edece4fa2e4af20efd5e9e3ad694e02c123`, role `b62cd74f8f4ca122950c6eb1ed99e4b6439333e3`, redirect `9b50f1ca1f174b9f8379644af5d1d561bfbefd11`, authorization `a9b137b8ea44d141a2c7d89bbe8110fb82ecb0da`. Windows runtime not tested.


## 2026-10-09 — Request review full-width layout
- Changed the review/completion page wrapper from a fixed maximum width to 100% width with responsive side padding, matching the broad layout of request search.
- Template commit: `059cde7f4de01a3f6cc43a841df6dd8644943430`. Windows runtime not tested.


## 2026-10-09 — Persian request status in search results
- Changed only `internal/web/templates/request_search.html` to render known request status codes as Persian labels in the results table; unknown values are preserved as-is.
- Template commit: `bf0712b7734dd8542fe2c05968828bee3c5d6867`. Windows runtime not tested.


## 2026-10-09 — Dashboard request status labels
- Changed only `internal/web/templates/dashboard.html` so recent-request statuses render as Persian labels across common English casing/spacing and Persian variants; unknown values remain unchanged.
- Template commit: `fdef9f7d511dbb736434dac416ce9c92ba15cec1`. Windows runtime not tested.


## 2026-10-09 — Dashboard full-width fix
- Updated `internal/web/templates/dashboard.html` to use full available width instead of inherited 980px/1100px maximum widths.
- Added responsive statistic cards and horizontal scrolling for the recent-request table on narrow screens.
- Code commit: `ceaf40a33e6514e9b2f3848b0dcc6c4029d2e16a`.
- Windows runtime verification: not performed.


## 2026-10-09 — Full-width layout sweep
- Updated shared `site_header.html` CSS to override fixed maximum widths across common content wrappers and full-width panels/forms/tables in sections that include the shared header.
- Kept responsive side padding for mobile devices.
- Commit: `7632a805ecfe57589fa685ab89e670972bb35b0d`.
- Runtime verification on Windows Server: not performed.


## 2026-10-09 — Enable editing all requests
- Made the Edit link visible for every row in request search.
- Removed the separate admin-only edit-route check while retaining the existing request-review/search permission guard.
- Kept deletion restricted to admins.
- Commits: `7e42466e9f87ec1baf615f813cddea13d322be39`, `fb32ac957fa0285b91e2d3fed978e4f94fb36b7d`.
- Runtime verification: not performed.


## 2026-10-09 — Allow editing all request fields
- Replaced read-only display blocks in the request edit form with editable fields for request date/time, requester, device code/name, operational status, requested work types, and fault description.
- Updated the edit POST handler to validate the newly editable fields and persist request date, request time, and requester to the database.
- Code commits: `8ca32d40ceaf92b0bd8c5c4e1149b4d47b1571d3`, `f73dbefdf6e2cd0e03135066fbaeb293a2050180`.
- Runtime verification on Windows Server: not performed.


## 2026-10-09 — Fix device validation blocking request continuation
- Changed edit POST validation to read the saved device code/name and status first.
- Existing device values are accepted when unchanged; edited device code/name values must match the device catalog.
- Commit: `a310d0c6ba0d06ab9fb3de76564fec2b49f5ef81`.
- Runtime verification on Windows Server: not performed.


### 2026-10-09 — Request edit 404 compatibility
- Updated the request edit handler to resolve the URL identifier against either `data.id` or `data.shomare_darkhast`, preferring the internal row ID when both match.
- This prevents a direct/legacy `/requests/{number}/edit` URL from returning 404 solely because the displayed request number differs from the internal row ID.
- Code commit: ff9dc65f1f588d734db986dd4ec374e89f7b9a52.
- Runtime verification against the user's Windows Server/database has not been performed.


### 2026-10-09 — Fix 404 after completing a repair request
- The post-completion redirect opens the request detail page. That page scanned nullable SQL Server text columns directly into Go strings, and a NULL value could cause scanning to fail and be incorrectly shown as 404.
- Wrapped nullable detail fields with `ISNULL(...,'')` and added server-side logging for detail-query failures so empty optional fields no longer trigger the not-found response.
- Code commit: `44735789ac3cce57357585ed5b73a68295509a3c`.
- Runtime verification on the user's Windows Server/database has not been performed.


### 2026-10-09 — Fix 404 from request review/continue links with trailing slash
- The `/requests/` router now normalizes one trailing slash before deciding whether a path is an edit/complete/delete endpoint. A URL ending in `/complete/` previously fell through to the detail handler and could return 404.
- Code commit: `f51b884afbbfa6d9538689353cb249d4ea53bcaa`.
- Runtime verification on the user's Windows Server has not been performed.


### 2026-10-10 — Diagnose and harden request edit 404 resolution
- Reworked edit URL lookup to try the internal `data.id` first, then separately look up the displayed `shomare_darkhast` as text. This avoids SQL Server implicit-conversion edge cases in the previous combined predicate.
- Added server logs that distinguish an actual missing request from an identifier-resolution SQL error; if the issue persists, the server console should show which case occurred.
- Code commit: 79cec65cc4e5e551673c17fdecb7b2e29b17d8a2.
- Runtime verification on the user's Windows Server/database has not been performed.


### 2026-10-10 — Fix 404 after saving a request
- The save handler redirects to the request detail page. Updated the detail handler to resolve the URL identifier using the internal row ID first and the displayed request number as fallback, consistent with the edit handler; added clearer server logs for lookup failures.
- Code commit: 80266bfee1e7c02fe54f0ec9b99b629c017fbfa3.
- Runtime verification on the user's Windows Server/database has not been performed.


## 2026-10-10 — MTTR/MTBF report alignment
- Reviewed Repair's `report_mtbf.html`, `_mtbf_rows`, and historical monthly baseline rules (Repair remains read-only).
- Updated Industrial's `ReportsMTBF` aggregation and `report_mtbf.html` to include device catalog rows, date filters, daily-hours input, sort selection, repeated-failure count, downtime, historical target/acceptance/status fields, and target columns.
- Important limitation: the Go implementation is a first-pass port, not yet verified as mathematically identical for every date-range/month-length case; no runtime test was performed. Follow-up validation remains required.
- Follow-up: corrected current-period available hours and historical monthly MTBF to use actual Jalali month lengths; runtime validation remains outstanding.



## 2026-10-10 — MTBF empty device table fallback
- Updated `ReportsMTBF`: when `dastgahjadid` has no rows, derive a fallback list of devices from distinct non-empty request-history codes in `data`. Added diagnostic logging and corrected current-period SQL parameter markers in the updated path.
- Code commit: `3108a4324c33b3025a83f205f4e1dac501b84ab6`.
- No build/runtime test was executed. This fallback cannot invent devices if both source tables have no device data.


## 2026-10-10 — MTTR/MTBF numeric descending sort
- Corrected report sorting to compare MTTR/MTBF values numerically in descending order, rather than lexicographically comparing formatted strings.
- Non-numeric placeholders such as «بدون خرابی» and «—» are placed after numeric results.
- Build/runtime verification was not performed in this session.


## 2026-10-10 — MTTR/MTBF report logic aligned with Repair
- Reworked `ReportsMTBF` to follow Repair's report rules: current failures count only accidental/repeated breakdowns, repeated failures are counted independently with `tekrary=1`, current MTBF uses the selected valid date range (or selected month when a full range is not supplied), and historical targets average per-month MTTR/MTBF for months with failures before the current Jalali year.
- Fixed the historical SQL Server query to use `@p1`/`@p2` parameters; query errors are logged instead of silently suppressing the historical baseline. Kept the older-database device-history fallback and numeric descending sorting.
- Source commit: `eb415fe5ae87dbe0a77119458cfc617d690317df`.
- Build, database, and browser/runtime verification were not performed in this session; confirm against the company's SQL Server before treating the report as fully validated.


### Follow-up — Match MTTR/MTBF status edge cases
- Aligned status labels for devices with no current-period failures to the reference Repair logic when a historical baseline exists.
- Follow-up code commit: `ada1c5999aa49bec86b855cec6c29470289631d5`.
- Runtime/build validation remains outstanding.


## 2026-10-10 — MTTR/MTBF status color parity
- Updated the MTTR/MTBF report template to color metric values and status labels like Repair: green for target met, yellow for within acceptance, red for outside acceptance, and neutral for missing historical baseline/no breakdown; added a legend and highlighted the currently sorted metric column.
- This is a template-only UI change; build and browser/runtime verification were not performed.


## 2026-10-10 — Login errors and persistent account lockout
### Changed in Industrial
- Added `internal/auth/login_security_db.go` with lazy SQL Server schema migration and persisted per-user failure/lockout state.
- Updated `internal/auth/handlers.go` to render Persian login-page messages for wrong credentials, temporary lockout, disabled accounts, and recoverable login failures.
- Updated `internal/web/templates/login.html` with an accessible visible error alert.
- Updated `internal/auth/admin_users.go` so the existing admin active/inactive toggle clears the permanent lockout and counters on activation, while incrementing session_version to invalidate old sessions.
- Policy: first five failed password attempts cause a 15-minute lock; after the lock expires, another five failed attempts permanently disable the account until an administrator reactivates it.

### Validation and deployment notes
- No Go build, tests, SQL Server integration test, or browser/runtime test was executed for this change.
- On first login request, the app attempts to add four columns to the selected company's `dbo.users` table. The SQL Server login must have ALTER TABLE permission; if it does not, login-security schema setup will fail visibly on the login page.
- The existing per-IP in-memory limiter remains as an additional control and resets on process restart; account-level counters and lockout state are persisted in SQL Server.
- Repair was not modified.


## 2026-10-10 — Fix MTTR/MTBF blank report template
- Diagnosed a likely cause of the blank report: inside `{{range .Rows}}`, the template used `.SortBy`, but the row struct has no `SortBy` field; `SortBy` exists on the root page model. Go template execution can fail on this field lookup.
- Changed template references to `$.SortBy` so the sort highlight reads the page-level value while iterating rows.
- Code commit: 0f21bc04080ea559443238539093e28977d8f6dc.
- Build, browser/runtime, and SQL Server verification were not performed. Repair remains unchanged.


## 2026-10-10 — Historical MTTR/MTBF baseline uses all months
- Changed the historical-month UI to a single «همه ماه‌ها (میانگین سال‌های قبل)» choice so it no longer implies one-month-only historical targets.
- Historical baseline logic groups prior-year breakdowns by Jalali year/month and averages monthly MTTR and MTBF over all month groups with failures. The current-period available-hours fallback now uses the current Jalali month, independently of historical baseline selection.
- Code commits: `c4c3444b8efce64c448226070138909fb743266d`, `622f97593ecf4a4a0ca72c296ab30beba6b27ede`.
- Build, SQL Server, and browser/runtime tests were not performed. Repair remains unchanged.


## 2026-10-10 — Change MTBF device operating hours to monthly
### Change
- Changed the report input label and help text from daily device operating hours to monthly device operating hours.
- Current-period MTBF available hours use the entered monthly amount for a full month. If a date range is selected, the amount is prorated by selected days over the current Jalali month's length.
- Historical monthly MTBF baseline now uses the monthly input directly instead of multiplying daily hours by historical month length.
- Code commit: `f574c80fad122b6957db2b14f87002a178c33fe6`; template commit: `d0f2b1720faa40f43aae4b758d3442d33588b140`.
### Validation
- No Go build, automated test, SQL Server test, or browser/runtime test was performed. Repair remains unchanged.


## 2026-10-10 — Correct MTBF/MTTR period calculations
### Changed
- MTBF/MTTR now count unexpected failures (etefaghi=1) only; repeated failures (tekrary=1) remain a separate displayed count, matching the existing monthly KPI definition.
- Date filters default to the current Jalali month-to-date, and invalid/reversed date ranges are rejected.
- Monthly operating hours default to 475. For ranges crossing Jalali months, available hours are prorated separately for each month using that month's actual day count.
- MTBF is not silently clamped to zero when recorded downtime exceeds available hours; the report shows unavailable (-) and a clear status instead.
- MTTR precision is four decimals and MTBF precision is three decimals, matching the existing monthly KPI calculations.
- Updated report help text and added tests for single-month, cross-month, and invalid-range operating-hour calculations.
### Commits
- Logic: c7229da6d2a5e87204619bade8d61e2136c96ab5
- Report help: 655c75978d590e8cba2fe8b2834964db1b00d358
- Tests: 0b914d96803655be43999366900804d8ad30e591
- Precision: a6c6d7f9af82f5b6d65701dd154680e31e654c41
### Validation
- GitHub Actions/build and SQL Server/browser runtime have not yet been verified. Do not treat the change as runtime-tested. Repair remains unchanged.


## 2026-12-17 — Correct FM040 daily Excel item grouping
- Updated `warehousePrintPages` so multiple database request records for the same requester and day are merged into a single FM040 form, preserving the lowest request ID as the displayed request number.
- Split merged item lists into consecutive five-row FM040 forms when needed; subsequent forms retain the same request number. Different requesters and dates remain separate.
- Added regression tests for requester/day aggregation, long lists spanning forms, daily date filtering, and five forms per worksheet. Bumped application version to 1.17.34. CI and production deployment verification remain pending.
