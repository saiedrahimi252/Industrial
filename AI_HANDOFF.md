# AI Handoff — Repair -> Go

## Purpose
Persistent handoff for every AI working on the Go rewrite.

## Mandatory reading order
1. GO_MIGRATION_SPEC.md
2. MIGRATION_STATUS.md
3. WORK_LOG.md
4. PROMPT_GO_REWRITE.md
5. Relevant source files in Repair
6. Relevant tests and SQL in Repair

Repair is read-only. Never commit changes there.

## Current state — 2026-10-06
- Source inventory completed.
- Destination foundation created.
- The Go project is intentionally NOT feature complete.
- Latest destination commit: 2cd92898e2fe7eed13e1d23d6a7afe8e3c24f676
- No source file in Repair was modified.
- No real credentials were copied.

## Implemented foundation
- Go module
- Environment configuration
- SQL Server connection/pooling foundation
- Jalali conversion foundation
- Persian/time normalization foundation
- Initial production metric functions and tests
- GitHub Actions test workflow
- Persistent migration/handoff/status logging

## Important warning
Do not mark the following as migrated merely because scaffolding exists:
- authentication
- permissions
- sessions
- tenants
- Repair requests
- production
- reports
- Excel
- templates
- SQL schema
- business rules

## Next AI task
Start with exact helper parity:
1. Read Repair/jalali.py in full.
2. Compare every function with internal/jalali/jalali.go.
3. Port missing behavior and create table-driven Go tests.
4. Read Repair/text_utils.py and tests/test_repair_helpers.py.
5. Port exact behavior and tests.
6. Record every action in WORK_LOG.md.
7. Update MIGRATION_STATUS.md and this handoff.
8. Only then proceed to auth.py.

## Session rule
Every AI must append a work-log entry before ending. The entry must state:
- what was inspected
- what changed
- tests run
- failures/blockers
- exact next step
- commit SHA


## 2026-10-06 foundation checkpoint
- Latest known destination HEAD: 2cd92898e2fe7eed13e1d23d6a7afe8e3c24f676
- Repair remains untouched.
- Next required work: exact helper parity, then auth/authorization, then route-by-route migration.


## 2026-10-06 helper/auth checkpoint
- Exact Jalali helper surface ported and tests added.
- Exact Persian normalization/time normalization semantics ported and tests added.
- parse_hours behavior ported with tests.
- Repair auth permission groups and endpoint permission map recorded in internal/auth/permissions.go.
- Full auth session/password compatibility is NOT yet complete; do not mark auth migrated.


## 2026-10-06 authentication checkpoint
- Re-inspected Repair/auth.py and the authentication/tenant/session section of app.py.
- Added Werkzeug PBKDF2-SHA256/scrypt verification foundation at internal/auth/password.go.
- Added AUTH_MIGRATION_SPEC.md and AUTH_WORK_LOG.md.
- Added golang.org/x/crypto dependency to go.mod.
- Confirmed route decorators include both permission-based and legacy role-based authorization; these must not be collapsed into a single rule.
- Attempted signed-session implementation was blocked by repository tool safety and is therefore NOT present.
- Route inventory artifact write was also blocked; route inventory must be recreated before route implementation.
- Tests were not executed in this session; no passing-test claim is made.
- Repair remains read-only.
- Latest destination commits: 3f6cc870b4626b015a721f6fc98f5681e1c68fc8 and 1aa5593f6459974a781117c9c8bb97475d768b89.
- Next exact step: map auth database schema and implement/test session + CSRF + login semantics, then build the route inventory.
