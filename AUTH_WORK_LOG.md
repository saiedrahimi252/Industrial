# Authentication Work Log — 2026-10-06

- Re-read Repair/auth.py as the source of truth.
- Re-read Repair/app.py authentication/session bootstrap, CSRF, login throttling, company selection, master-company entry and section selection.
- Confirmed authentication is coupled to tenant selection, session_version, CSRF, audit_log, permission persistence and safe next-url handling.
- Added a Werkzeug password-hash verification foundation in internal/auth/password.go for PBKDF2-SHA256 and scrypt. This is not yet a complete login implementation.
- Attempted to add a signed Go session implementation; the repository write was blocked by the tool safety layer, so no session implementation should be assumed present.
- No changes were made to Repair.

Next: implement database-backed auth and middleware only after mapping the existing users/audit/tenant schema; then add route inventory and route-by-route migration.