# Work Log

This file is append-only in spirit: do not erase previous entries. Add a new dated entry for every meaningful migration action.

## 2026-10-06 — Initial migration session
### Action
- Scanned the complete recursive tree of Repair without writing to Repair.
- Confirmed 109 tree entries / 105 files.
- Confirmed major source sizes and route/function counts.
- Inspected the AI_CONTEXT project instructions and production metric/OEE/ERD specifications.
- Created the persistent migration specification, status and handoff documents in game.

### Important findings
- Repair contains 15 Python files, 65 HTML templates, 2 JavaScript files, a large SQL Server schema/script and an XLSX source.
- app.py contains 70 Flask route decorators and substantial shared/security/business logic.
- production.py contains 29 production routes plus OEE/availability/quality/performance logic.
- Existing tests must be treated as behavioral specifications.
- Repair explicitly requires AI handoff/changelog discipline; this Go project adopts the same principle.

### Safety
- No file in Repair was modified.
- No real .env/credentials were copied to game.

### Next action
Build and test the Go foundation, then migrate modules in dependency order.


## 2026-10-06 — Foundation checkpoint
### Done
- Created Go foundation, tracking documents and CI workflow in game.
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

### Changed in game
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

### Changed in game
- Added AUTH_MIGRATION_SPEC.md with explicit authentication parity requirements.
- Added AUTH_WORK_LOG.md.
- Added internal/auth/password.go as a compatibility foundation for Werkzeug PBKDF2-SHA256 and scrypt hashes.

### Important limitation
- A signed session implementation was attempted but the repository write was blocked by the tool safety layer. Therefore it must not be considered present or complete.
- Authentication remains incomplete; do not mark session, CSRF, login, tenant/master, or authorization parity as done.
- Repair remains read-only.
