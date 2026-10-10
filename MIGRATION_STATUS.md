# Migration Status

Last updated: 2026-10-06

## Overall
**Phase 1 — Foundation and source inventory: IN PROGRESS**

This is not yet behaviorally equivalent to Repair.

## Source inventory
- [x] Full recursive tree inventory
- [x] Counted files by type
- [x] Inspected Python function/route surface
- [x] Identified existing tests
- [x] Identified production metric specifications
- [ ] Full semantic review of every HTML template
- [ ] Full semantic review of every SQL object/query
- [ ] Full semantic review of every Python function body
- [ ] Full semantic review of every Excel workflow

## Go foundation
- [x] go.mod
- [x] environment configuration model
- [x] SQL Server connection foundation
- [x] Jalali conversion foundation
- [x] Persian/time normalization foundation
- [x] initial OEE/Quality/Performance/interval test foundation
- [x] helper parity pass (Jalali/text/time/parse_hours)
- [x] GitHub Actions test workflow
- [ ] exact authentication parity
  - permission groups/endpoint map: [partial]
  - Werkzeug hash verification foundation: [partial]
  - signed Go session: [implemented as foundation; integration pending]
  - CSRF token primitive: [implemented as foundation; middleware/integration pending]
- [ ] authorization parity
- [ ] session parity
- [ ] tenant/master company parity
- [ ] route parity
- [ ] business logic parity
- [ ] reports parity
- [ ] Excel parity
- [ ] production parity
- [ ] UI/template parity
- [ ] complete test parity
- [ ] production build/run validation against SQL Server

## Current files
- GO_MIGRATION_SPEC.md
- MIGRATION_STATUS.md
- AI_HANDOFF.md
- WORK_LOG.md
- AUTH_MIGRATION_SPEC.md
- AUTH_WORK_LOG.md
- .env.example
- Go foundation under cmd/ and internal/

## Important correctness note
The production metric foundation is based only on the documented current metric contract discovered in Repair. It is not being presented as a complete migration of production.py.

## Next concrete work
1. Complete exact auth database/session/CSRF behavior from Repair.
2. Extract every route and dependency from app.py into a route inventory before implementation.
3. Migrate app.py route-by-route, preserving permissions, templates and SQL behavior.
4. Preserve all 65 templates and both static JS files.
5. Migrate tenant/tasks/reports/inspections/devices/contractors/goods/consumables/notifications.
6. Migrate production.py and import_production_excel.py.
7. Port all existing Python tests to Go and add integration tests.
8. Extract SQL schema/query dependencies from repair_sqlserver.sql and validate against existing data.


### 2026-10-06 auth/tenant integration checkpoint
- Added auth service + RequireLogin middleware foundation.
- Added audit repository foundation.
- Added tenant master/company repository foundation and exact Repair plan limits.
- Repository permission loading now separates permission keys from permission modes.
- Still pending: actual /login, /logout, /section-select, /select-company, /master/* handlers; CSRF middleware integration; master DB bootstrap/create-database behavior; company DB session switching; master impersonation read-only enforcement; end-to-end session-version invalidation.
- Tests have not been executed in this environment/session.


### 2026-10-06 HTTP auth checkpoint
- Login/logout handler foundation added but not yet composed into the server.
- Session validation middleware exists.
- UI/template parity and CSRF enforcement remain pending.
- Tenant/company and master routes remain pending.
- No tests executed.


### 2026-10-06 security checkpoint
- CSRF and security-header middleware foundation added.
- Master impersonation now has explicit session state and write blocking.
- Focused tests added but not executed.
- Remaining: exact template parity, server composition, full before-request section/company/session-version middleware, and route migration.


### 2026-10-06 server composition checkpoint
- Auth/tenant/CSRF/security middleware is now composed in the Go HTTP server.
- Company/session-version/section guards are represented.
- Login/logout/master/company routes are registered.
- Exact templates, flash semantics, master access logging, setup database bootstrap, and full route handlers remain incomplete.
- Tests/build have not been executed.


### 2026-10-06 template/tenant integration checkpoint
- [x] Embedded Go HTML template renderer foundation
- [x] Login/company/master/section placeholder responses replaced with real HTML templates
- [x] Section permission gates added for Repair and Production permission families
- [x] Tenant middleware request-context correction
- [x] Master impersonation CSRF test fixture corrected
- [ ] Exact flash-message parity
- [ ] Exact master DB bootstrap and initial company bootstrap
- [ ] Master access audit logging
- [ ] Full setup route parity
- [ ] CI green verification for the latest changes


## 2026-10-06 — Permission parity + plan limits
- Exact Repair legacy permission mapping from auth.py was ported into Go migration logic, including production_access -> ALL_PERMISSIONS and one-time migration marker.
- Authentication now runs the legacy permission migration before loading permissions/modes.
- User permission persistence and view/write enforcement remain available through auth Repository methods.
- Tenant CompanyLimit now mirrors Repair company_limit for users/devices and preserves enterprise unlimited limits.
- No CI-green claim is made for these newest commits until GitHub Actions exposes a completed run.


### 2026-10-06 — Admin user management checkpoint
- [x] Admin user creation foundation
- [x] Permission selection + view/write mode parsing in creation flow
- [x] Transactional user/permission/production-employee creation
- [x] Production employee reuse for an existing unlinked personnel record
- [x] Self-protection for toggle/delete and password-reset session-version invalidation
- [ ] Admin user edit route parity
- [ ] Production-employee account creation route parity
- [ ] Separate production-access/role endpoints and self-session refresh parity
- [ ] Exact flash/redirect/template parity
- [ ] CI green verification for the newest admin-user commits


### Latest verified progress — 2026-10-06
- Admin user handler compile blocker fixed; no test/CI success is claimed until a workflow run is available.
- Admin users view now receives the canonical permission groups.
- Core company schema bootstrap corrected for source-compatible `users.created_at` nullability and `audit_log.user_id` BIGINT.
- Permission persistence now filters keys through the canonical permission registry.
- Remaining admin parity: edit user, production employee account creation, explicit role/production-access actions, transactional create parity, and self-session refresh.


- 2026-10-06: Added production-employee account creation parity and wired its POST route. CI not yet re-run for these latest commits.


## 2026-10-06 — Admin users hardening
- Admin user creation is now transactional across users, permissions/modes, and production employee linkage.
- Canonical permission schema columns are used consistently by admin user mutation paths.
- Production access is derived from selected production permissions for non-admin users, matching Repair semantics.
- Admin UI now exposes the remaining core user actions (role, production access, reset password, activation, deletion, edit).
- CI remains unverified for the latest commit; do not mark this track green until a completed workflow run is observed.
- 2026-10-06: Production Master Data foundation added: tenant-aware permission-protected routes plus verified Products/Stations/Machines/Employees/Shifts schema and initial CRUD UI.

- 2026-10-06: Production is frozen for now: no active production routes or new production schema bootstrap; continue migration on Repair core only.

- 2026-10-06: Repair core migration resumed: foundational CMMS tables and a permission-protected Repair dashboard are now wired. This is not full parity yet. Production remains frozen.

- 2026-10-06: Repair device management is now started with device registry + passport schema foundation. Full FM107 parity/export and device profile parity are still pending; no test result claimed.

- 2026-10-06: Device management now covers core target fields, profile view, edit, and delete. Full source FM107 edit/import/export and product-usage UI are still pending.

- 2026-10-06: Repair request creation/search foundation is wired. Full parity is not claimed: duplicate detection, exact Jalali/time validation, edit/review workflow, audit/notifications and contractor/material persistence remain.
\n## 2026-10-06 — Repair request parity continuation\n- [x] Source-derived request creation validation: work type, device code/name, operational status\n- [x] Jalali date/time enforcement for request creation\n- [x] 90-day duplicate-request detection foundation\n- [x] Transaction-safe SQL Server request-number allocation\n- [x] Device search/history request APIs\n- [x] Request search/detail foundation\n- [ ] Full request edit/review/completion workflow\n- [ ] Contractor/material persistence parity\n- [ ] Repair request audit/event/notification parity\n- [ ] Exact request template/UX parity\n- [ ] Go test/build execution and CI verification\n\nProduction remains frozen by project direction. Repair source remains read-only.\n
## 2026-10-06 — Repair request edit/completion pass
- [x] Request edit route foundation
- [x] Save-progress / complete state transition foundation
- [x] Transactional replacement of `mojry` rows
- [x] Transactional replacement of `mvademasrafi` rows
- [x] Request detail exposes edit action
- [ ] Exact contractor/material validation and source-side reference checks
- [ ] Repair event/audit/notification parity for edit/complete
- [ ] Admin-only request deletion parity
- [ ] Exact request edit UI parity
- [ ] Build/test/CI verification

## 2026-10-06 — Repair request event/audit continuation
- [x] Request event/audit persistence foundation
- [x] Reviewer notification persistence foundation
- [x] Contractor/material row structure validation
- [ ] Exact notification deduplication parity
- [ ] Exact source audit IP/user-agent parity
- [ ] Request delete parity
- [ ] Build/test/CI verification

## 2026-10-06 — Repair request deletion parity
- [x] Transactional request deletion route
- [x] Delete child contractor/material rows with request
- [x] Delete event/audit trail before request removal
- [ ] Exact source redirect/flash/UI parity
- [ ] Full request-flow tests and CI verification


### 2026-10-06 — Request parity hardening
- Request deletion permission corrected to admin-only.
- Request edit validates contractor/material code and name against mojryjadid / kalajadid.
- Canonical SafeNextURL is used for request redirects.
- /requests/<id>/complete is wired and pending requests transition to in_progress when review is opened.
- Duplicate detection now combines edit-distance similarity with token overlap at the existing 0.72 threshold.
- Runtime/build verification remains pending; no green CI claim.
- Production remains frozen.

### 2026-10-06 — CI diagnosis
- Latest workflow failed in gofmt before tests.
- Root cause: malformed route block in cmd/server/main.go; request tokenization compile issue was separately corrected.
- A corrected server version is staged, but promotion to main is currently blocked by the connector safety layer.
- Current main must not be treated as build-green.

### 2026-10-06 — CI route syntax fix
- Fixed the remaining `cmd/server/main.go` `/devices/` route syntax error identified by GitHub Actions gofmt.
- Commit: `0cc1f88f3c56f481c91d80d1165f0720c63c0a4b`.
- CI/test status remains pending verification; no green claim yet.
- Production remains frozen; Repair source remains read-only.

### 2026-10-07 — Repair device/FM107 continuation
- Device registry: [partial]
- Device profile/passport persistence: [implemented foundation; source-compatible 17-field storage]
- Device product usage persistence: [implemented foundation; source-compatible JSON storage]
- FM107 Excel import/export: [not yet migrated]
- Device/request UI parity: [partial]
- Automated build/test verification: [pending]

The migration remains behaviorally incomplete. Production remains frozen; Repair remains the active migration phase.

### 2026-10-07 — FM107 export continuation
- FM107 data export: [implemented]
- Historical FM107 visual template parity: [blocked pending reference workbook]
- FM107 import from historical template: [blocked pending reference workbook]
- Request search/export parity: [next]


## 2026-10-07 — انتقال جستجو/خروجی درخواست‌های تعمیرات
- مسیر `/requests/export` به Go app اضافه شد.
- خروجی Excel با همان جستجوی درخواست فعلی پشتیبانی می‌شود و فیلترهای متن/تاریخ/وضعیت/وضعیت عملیاتی را به SQL منتقل می‌کند.
- فایل XLSX بدون وابستگی خارجی و با شیت RTL تولید می‌شود و لینک خروجی در صفحه جستجوی درخواست‌ها اضافه شد.
- خروجی شامل شماره، تاریخ، کد و نام دستگاه، درخواست‌کننده، شرح نقص، شروع/اتمام، وضعیت درخواست و وضعیت دستگاه است.


## 2026-10-07 — تکمیل parity درخواست تعمیرات
- جزئیات درخواست اکنون تاریخچه رویدادها، مجری‌های انجام کار و مواد/قطعات مصرفی را نمایش می‌دهد.
- وضعیت درخواست به برچسب فارسی نمایش داده می‌شود و برای درخواست‌های در انتظار بررسی مسیر شروع بررسی در دسترس است.
- صفحه جستجو فیلترهای وضعیت، بازه تاریخ، کد دستگاه و درخواست‌کننده را در کنار جستجوی عمومی ارائه می‌کند.


## 2026-10-07 — Request edit usability checkpoint
- Request edit prefill: [implemented]
- Saved work-type/status/department flags restored: [implemented]
- Saved contractor/material rows restored: [implemented]
- Child-row linkage uses internal request ID: [implemented]
- Automated build/test/CI verification: [pending]
- Manual end-to-end test: [next]


## 2026-10-07 — نهایی‌سازی بازیابی فرم ویرایش درخواست
- handler و template صفحه ویرایش به‌صورت قطعی به بازیابی نوع کار، وضعیت دستگاه، فلگ‌های واحد/تأخیر و child rowهای مجری/مواد متصل شدند.
- ثبت مجدد child rowها با کلید داخلی `data.id` بررسی شد.
- routeهای `/requests`, `/requests/export`, `/requests/{id}`, `/edit`, `/complete` و `/delete` بررسی ساختاری شدند.
- CI برای commitهای اخیر هنوز run/status برنمی‌گرداند؛ تأیید build خودکار همچنان pending است.


## 2026-10-09 — CI and request-search parity review
- [x] Verified latest main workflow run 37908794138: gofmt, go mod download, and go test ./... completed successfully for commit b2bb8c31ea8ac534e0ef240c34bdd9942dd0c6d5.
- [ ] go vet ./... verification
- [ ] Explicit go build ./... verification
- [ ] SQL Server integration and manual runtime verification
- [ ] Request search pagination parity: Repair uses count + page/per_page (default 25, bounds 10–100) and out-of-range page redirect; Go currently limits to TOP 100 and omits count/pagination.
- Overall migration remains incomplete; CI success does not establish behavioral parity.


## 2026-10-09 — Company selection screen
- [x] Removed shared application navbar from the initial company-selection template; the company selector and master-login link remain.
- [ ] Browser/manual runtime verification pending.


## 2026-10-09 — Section selection UI
- [x] Removed shared application navbar from repair/production section selection screen.
- [ ] Browser/manual runtime verification pending.


## 2026-10-09 — Repair navbar layout
- [x] Updated shared header CSS to wrap navigation items and improve narrow/mobile layout.
- [ ] Browser/manual verification pending.


## 2026-10-09 — Device passport entry
- [x] Clarified and visually emphasized the device passport link separately from editing the device's basic information.
- [ ] Verify the full passport page loads and saves against a running app/database.


- 2026-10-09: Compatibility fix for device passport `device query failed`: profile lookup now requires only `cod` and `name`; target metrics are loaded separately so legacy company schemas missing metric columns do not block passport editing. Commit `5a964b1e2b0cf81b1c5a4a9651db4c39fc4514b1`. Runtime verification pending.

## 2026-10-09 — Device query error follow-up
- `/devices` now queries `cod,name` independently from optional target metrics, matching the compatibility handling in the passport profile.
- Diagnostic logs now record the underlying identity query/scan error or optional metric query error server-side. If the generic error persists, inspect deployment logs for `device list identity query failed` or `device passport identity query failed`.
- Commit: 269fd9a5fcdba08c2b96285ac3694bbb7349a307. No live SQL Server validation performed.

## 2026-10-09 — Device passport SQL parameter correction
- Converted SQL parameter placeholders in `internal/repair/devices.go` from `?` to SQL Server `@pN` markers, including device identity lookup, passport insert/update, target metrics, and product usage.
- Commit: 607a5ef5f66a707aca880b5f75a02f94dd521f44. Runtime verification remains pending.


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


## 2026-10-09 — Review queue registration date and device status
- Added request registration date/time columns to «بررسی و انجام» using `tarikhdarkhast` and `timedarkhast`.
- Added red/yellow/green operational status labels and stable status-priority sorting: stopped, likely to stop, running, then unknown; newest requests appear first within each status group.
- Commits: `02e0fa10024f2ee109ec365c34195fc58d7d9d89`, `8c52659986a4733dd21f4eee490daf1388bc1c82`.
- Live SQL Server and browser verification pending.


## 2026-10-09 — Review queue action route follow-up
- The review action now links to `/requests/{id}/complete`, which marks a pending request in progress and then renders the existing edit/review form.
- Commit: `f110b7d047099ef00cfe9e72d41fea2c3edc67ee`.
- Live 404 reproduction and deployment validation are still pending.


## Request review error diagnostics (2026-10-09)
- [x] Log the underlying SQL error when the status update for `/requests/{id}/complete` fails.
- [ ] Pull the latest code on the Windows server, restart the app, reproduce the issue, and capture the CMD error output.
- [ ] Verify the deployed database schema and runtime after the actual error is available.


## Request review SQL Server parameter fix (2026-10-09)
- [x] Change the review status update query parameter from `?` to SQL Server-compatible `@p1`.
- [ ] Pull latest `main` and restart the application on Windows.
- [ ] Verify request 1823 can be opened for review and inspect any subsequent error.


## 2026-10-09 — Request review 404 follow-up
- [x] Fix SQL Server parameter syntax in the request detail query used by the review/edit form (`WHERE id=@p1`).
- [x] Log the detail-query error instead of silently converting it to a 404 without diagnostics.
- [x] Use `@p1` for the review form's existing contractor/material lookups.
- Commit: `15d0ce4768a95199048d2270921fa4bc779ccda9`.
- [ ] Update/restart the Windows instance and verify `/requests/1822/complete` in the browser; live verification remains pending.


## 2026-10-09 — Nullable values in request review
- [x] Apply `ISNULL` defaults in the edit form SELECT for nullable text and integer fields after request 1822 produced a NULL-to-string Scan error.
- Commit: `ac078a7b9c841e6c72bd93d6c97d479fcfa72150`.
- [ ] Restart updated Windows application and verify the review form opens.


## 2026-10-09 — Request review UI refresh
- [x] Inspect the retired `Repair` request completion/edit template as the visual/flow reference.
- [x] Restyle `internal/web/templates/request_edit.html` with responsive RTL cards, clearer sections, improved contractor/material tables, and visible save/continue vs complete/close actions.
- [ ] Verify template rendering and form submission against the live Windows SQL Server instance.
- Code commit: `097c1d5b9e8577fcce2f97bf55ba3836fd2fae2d`.

- Follow-up: request work-type checkboxes were preserved in commit `154adbe10eb139b26d5187758f93fc8364df6e54`.


## 2026-10-09 — Request information summary layout
- [x] Show request date/time, requester, device code/name, requested work type, fault description, and device operational state as labeled summary cards.
- [x] Extend the review query to load request date/time and requester safely when values are NULL.
- [ ] Verify the updated template and form submission on the Windows runtime.
- Commits: `98c7d07c2a4e7861ff267225e88e9373770e4079`, `e65a4b0a28185a3df535578548bd92fe2472f398`.


## 2026-10-09 — Request edit form usability
- [x] Separate related-work units and delay causes visually in the request completion form.
- [x] Auto-insert `/` in date inputs and `:` in time inputs while typing digits; exclude machine downtime duration from time masking.
- Note: UI changes are committed in `7904c83bb1b9ec0950bc3c5acea21ec07575caad`; Windows Server runtime verification remains pending.


## 2026-10-09 — Build syntax correction
- [x] Fixed missing newline/statement separator after the request detail Scan call in `internal/repair/requests.go`.
- Commit: `dca17b1a08536ef4a4b994a86c075b9ecab218d1`; Windows build verification is still pending.


## 2026-10-09 — Operational status presentation
- [x] Added a colored badge for the request-time machine status in the request edit summary: red for stopped, green for running/active, amber for other or missing values.
- Template commit: `7b7c670b970278bf8d3021f75740dbe98faea8a9`; runtime verification pending.


## 2026-10-09 — Related unit options refined
- [x] Related-work units now contain only برق and مکانیک; ابزارسازی، تأمین قطعه، کنترل، تأسیسات، تولید and سایر علل تأخیر are grouped under delay causes.
- Commit: `b1254ad4725409c9872b04f0afa99a5a8af13c66`; runtime verification pending.


## 2026-10-09 — Consumable part autocomplete
- [x] Added searchable name suggestions for consumable parts on the request completion form, displaying each item with its code and filling the unit after selection.
- Commit: `9e20cb700102255e971312cba82537d492c8a7c7`; runtime verification pending.


## 2026-10-09 — Enforce consumable catalog membership
- [x] New request submission now checks every consumable part against `kalajadid` by code and matching name; non-listed or mismatched items are rejected. The form also requires an exact autocomplete suggestion.
- Commit: `9318a806ce5ed85080d31982bb34388140593d5b`; runtime verification pending.


## 2026-10-09 — Date mask correction
- [x] Fixed date auto-formatting to produce `YYYY/MM/DD` from up to eight digits and enabled masks on existing contractor rows.
- Commit: `9ba1a2f3f3a89c44c80aac37a711da85ec8d563b`; runtime verification pending.


## 2026-10-09 — Date mask regex follow-up
- [x] Corrected the escaped digit-filter regex in the date/time input mask so non-digit characters are removed before formatting.
- Commit: `36084b380a7a4670f22dc9c06eb0b676b2d6e52d`; runtime verification pending.


## 2026-10-09 — Persian/Arabic date and time digits
- [x] Date/time masks now convert Persian and Arabic-Indic digits before applying separators.
- Commit: `07f33e6d0eccab79bf421a84b016f9418ebd71f5`; runtime verification pending.


## 2026-10-09 — Persian device status label
- [x] Map common English `stopped` and `running` operational values to Persian labels in the request summary.
- Template commit: `6a6d89aa1d4b6b07c250754b853ee1e5f16b930d`; runtime verification pending.


## 2026-10-09 — Admin-only request search actions
- [x] Added admin-only edit and delete controls per request row; delete requires confirmation.
- [x] Passed session role into search template and enforced admin role on direct `/requests/{id}/edit` access. Existing delete handler remains admin-only.
- Commits: `1e4d8edece4fa2e4af20efd5e9e3ad694e02c123`, `b62cd74f8f4ca122950c6eb1ed99e4b6439333e3`, `9b50f1ca1f174b9f8379644af5d1d561bfbefd11`, `a9b137b8ea44d141a2c7d89bbe8110fb82ecb0da`. Runtime verification pending.


## 2026-10-09 — Full-width request review page
- [x] Updated the request review/completion layout to use the full available page width instead of a centered 1180px container.
- Template commit: `059cde7f4de01a3f6cc43a841df6dd8644943430`; runtime verification pending.


## 2026-10-09 — Persian request status in search results
- [x] Translated known request status codes in the request search results table at template level only; no database values or workflow logic changed.
- Template commit: `bf0712b7734dd8542fe2c05968828bee3c5d6867`. Runtime verification pending.


## 2026-10-09 — Dashboard request status labels
- [x] Updated only the dashboard template to normalize known request status variants to Persian labels in the recent requests table.
- Template commit: `fdef9f7d511dbb736434dac416ce9c92ba15cec1`. Runtime verification pending.


## 2026-10-09 — Dashboard layout correction
The dashboard template now overrides shared page-width constraints for the dashboard body, heading, cards, and recent-requests panel, with responsive handling for small screens. Code commit: `ceaf40a33e6514e9b2f3848b0dcc6c4029d2e16a`. Runtime behavior has not been verified on the Windows server.


## 2026-10-09 — Shared page width normalization
Shared header CSS now removes restrictive max-width rules from common application content containers and expands panels/forms/tables to the available viewport width, including responsive padding. Commit: `7632a805ecfe57589fa685ab89e670972bb35b0d`. Not runtime-verified on the Windows Server.


## 2026-10-09 — Request editing permissions
All requests in request search now show an Edit link. Authorized users with `repair.request_review` or `repair.request_search` can open the edit route; delete remains admin-only. Commits: `7e42466e9f87ec1baf615f813cddea13d322be39`, `fb32ac957fa0285b91e2d3fed978e4f94fb36b7d`. Not runtime-verified on Windows Server.


## 2026-10-09 — Full request editing
The edit form now exposes the original request fields for editing (request date/time, requester, device code/name, device operational status, requested work types, and fault description). The edit handler validates and saves the request date/time and requester as well as the fields it already handled. Commits: template `8ca32d40ceaf92b0bd8c5c4e1149b4d47b1571d3`; handler `f73dbefdf6e2cd0e03135066fbaeb293a2050180`. Runtime verification remains pending.


## 2026-10-09 — Existing device values during request edits
The edit handler now checks the device catalog only when the device code/name pair is changed. Unchanged existing values are allowed through so legacy requests can be edited and continued; changed device values still require a valid catalog match. Commit: `a310d0c6ba0d06ab9fb3de76564fec2b49f5ef81`. Runtime verification pending.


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


## 2026-10-10 — MTTR/MTBF report
- [x] Expanded Go report UI and report aggregation toward Repair's MTTR/MTBF report (device catalog, filters, sorting, repeated failures, historical target/status columns).
- [ ] Verify calculations against Repair fixtures and production SQL Server data; validate date-range available-hours semantics and historical baseline parity.
- [ ] Add/export Excel output parity if required.
- [x] Corrected available-hours period for selected date ranges and per-month historical MTBF baselines.



## 2026-10-10 — MTBF empty device table fallback
- [x] Added fallback to list known devices from `data` when `dastgahjadid` is empty, and added server-side logs for catalog/fallback failures.
- [ ] Verify with the user's tenant database; if neither catalog nor request history contains devices, populate/restore the device catalog separately.
- Code commit: `3108a4324c33b3025a83f205f4e1dac501b84ab6`. Runtime test not performed.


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


## 2026-10-10 — Login failure handling and account lockout
- [x] Login page displays an explicit Persian error instead of a generic blank/error page for invalid credentials and lockout states.
- [x] Persistent per-account failed-attempt counters in SQL Server.
- [x] First group of five failures locks the account for 15 minutes.
- [x] Second group of five failures disables the account until an administrator reviews and reactivates it.
- [x] Administrator reactivation clears the login lockout state and increments session_version.
- [ ] Build/test and end-to-end validation against the deployment SQL Server.
- Note: implementation and schema migration are committed, but runtime verification has not been performed.


### 2026-10-10 — Fix MTTR/MTBF blank report template
- [x] Corrected `report_mtbf.html` template scope: use root `$.SortBy` within row iteration instead of looking for `SortBy` on an individual row.
- [ ] Confirm report renders and displays calculated rows in the deployed Windows Server/browser against the company SQL Server.
- Code commit: 0f21bc04080ea559443238539093e28977d8f6dc. Build/runtime verification not performed.


### 2026-10-10 — Historical MTTR/MTBF baseline uses all months
- [x] Set the historical baseline selector to «همه ماه‌ها» and clarify that targets average prior-year monthly results across all months with failures.
- [x] Decoupled the current-period available-hours fallback from the historical selector; without a valid date range it uses the current Jalali month.
- [ ] Validate calculations and rendering against the deployment SQL Server; no build/runtime test performed.
- Code commits: `c4c3444b8efce64c448226070138909fb743266d`, `622f97593ecf4a4a0ca72c296ab30beba6b27ede`.


## 2026-10-10 — MTBF monthly operating-hours input
- [x] Renamed the MTBF input to monthly device operating hours and updated its explanatory text.
- [x] Current-period available hours use the monthly amount for a full month and prorate it by selected-day count for a date range.
- [x] Historical monthly MTBF baseline uses the entered monthly amount directly.
- [ ] Validate date-range calculations and report rendering against the deployment SQL Server; no build/runtime test performed.
- Code commit: `f574c80fad122b6957db2b14f87002a178c33fe6`; template commit: `d0f2b1720faa40f43aae4b758d3442d33588b140`.
