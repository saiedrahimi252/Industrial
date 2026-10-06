# AI Handoff — Repair -> Go

## Purpose
This file is the persistent handoff for every AI working on the Go rewrite.

## Read before doing any work
1. GO_MIGRATION_SPEC.md
2. MIGRATION_STATUS.md
3. WORK_LOG.md
4. PROMPT_GO_REWRITE.md
5. Then inspect the relevant source files in Repair. Repair is read-only.

## Current state
- Destination repository: game
- Source repository: Repair
- Source code has NOT been modified.
- Go migration has started with a foundation only.
- No claim of feature-complete parity has been made.

## Completed in this phase
- Full source tree inventory.
- Initial source metrics collected.
- Migration rules documented.
- Go architecture boundary established.
- Persistent work log established.
- Handoff mechanism established.
- Core Go foundation is being added.

## Not complete
- Authentication parity
- Multi-tenant/master-company parity
- Repair request workflows
- Devices/equipment
- Contractors/goods/consumables
- Inspections
- Tasks
- Notifications/audit
- Reports
- Excel import/export
- Production module
- OEE/metrics integration
- 65 HTML templates
- JavaScript behavior
- SQL schema/migrations
- Full test parity

## Next AI must
1. Continue from MIGRATION_STATUS.md; do not restart discovery.
2. Read the relevant source code in Repair before implementing each module.
3. Implement one module at a time.
4. Add/port tests before marking a module complete.
5. Update WORK_LOG.md after every meaningful change.
6. Update MIGRATION_STATUS.md after every module.
7. Update this file with exact next steps, tests and commit SHA.
