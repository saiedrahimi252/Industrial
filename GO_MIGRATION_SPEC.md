# Go Migration Specification

## Source of Truth
- Source repository: saiedrahimi252/Repair
- Destination repository: saiedrahimi252/Industrial
- Source branch: main
- Rule: Repair is READ-ONLY. No file in Repair may be changed by this migration.
- All implementation, documentation, tests, and migration logs belong in Industrial.

## Source Inventory (initial complete tree scan)
- Total tree entries: 109
- Files: 105
- Python: 15
- HTML templates: 65
- Markdown: 15
- JavaScript: 2
- SQL: 1
- XLSX: 1
- Other config/log/text files: remaining
- Main Python surface:
  - app.py: 4,544 lines / 138 functions / 70 Flask route decorators
  - production.py: 3,732 lines / 57 functions / 29 production routes
  - database.py: 1,268 lines / 44 functions
  - auth.py: 385 lines / 22 functions
  - import_production_excel.py: 988 lines / 25 functions
  - tenant.py: 312 lines / 14 functions
  - tasks.py: 251 lines / 8 functions
  - import_legacy_data.py: 194 lines / 4 functions
  - jalali.py: 171 lines / 8 functions
  - text_utils.py: 74 lines / 2 functions
  - run_production.py: 37 lines / 1 function
- SQL source: repair_sqlserver.sql (~1.2 MB)
- Existing tests: 4 test files, covering metrics, OEE, report aggregation and helpers.

## Mandatory migration rules
1. Do not simplify behavior.
2. Do not delete an existing source feature because it is inconvenient to port.
3. Do not invent formulas.
4. Do not alter Repair.
5. Do not copy real secrets from Repair.
6. Every migration action must be logged in WORK_LOG.md.
7. Every session must update MIGRATION_STATUS.md and AI_HANDOFF.md.
8. A later AI must read these files before changing anything.
9. If behavior is unclear, inspect source callers, SQL, templates, tests and AI_CONTEXT before deciding.
10. Any unavoidable difference must be recorded explicitly.

## Architecture target
- Go HTTP server using net/http.
- SQL Server using github.com/microsoft/go-mssqldb.
- Server-rendered HTML templates to preserve the existing UI.
- Explicit packages for auth, database, domain/services, handlers, reports and production.
- Parameterized SQL only.
- Environment-driven configuration only.
- UTF-8 and Persian RTL support preserved.
- Jalali date behavior preserved.
- No secrets in Git.

## Source-to-Go mapping status
- Flask app/routing -> Go HTTP handlers/router: IN PROGRESS
- auth.py -> internal/auth: IN PROGRESS
- database.py -> internal/database: IN PROGRESS
- jalali.py -> internal/jalali: IN PROGRESS
- text_utils.py -> internal/textutils: IN PROGRESS
- production.py -> internal/production: NOT YET MIGRATED
- import_production_excel.py -> internal/importexcel: NOT YET MIGRATED
- tenant.py -> internal/tenant: NOT YET MIGRATED
- tasks.py -> internal/tasks: NOT YET MIGRATED
- 65 templates -> templates/: NOT YET MIGRATED
- static JS -> static/: NOT YET MIGRATED
- SQL schema -> migrations/: NOT YET MIGRATED
- tests -> Go tests: NOT YET MIGRATED

## Verification baseline
The Python source contains tests for:
- interval union/subtraction
- shift windows including midnight crossing
- Quality
- Performance
- OEE
- production aggregation
- Persian/time normalization

These tests are specifications for the Go implementation and must be ported before the corresponding modules are marked complete.
