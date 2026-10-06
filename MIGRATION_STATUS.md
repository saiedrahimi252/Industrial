# Migration Status

Last updated: 2026-10-06

## Overall
**Phase 1 — Foundation and source inventory**

Overall completion is intentionally marked **IN PROGRESS**. The project is not yet behaviorally equivalent.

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
- [x] configuration model
- [x] SQL Server connection foundation
- [x] Jalali conversion foundation
- [x] Persian/time normalization foundation
- [ ] authentication parity
- [ ] authorization parity
- [ ] session parity
- [ ] tenant/master company parity
- [ ] route parity
- [ ] business logic parity
- [ ] reports parity
- [ ] Excel parity
- [ ] production parity
- [ ] UI parity
- [ ] test parity

## Rule for status
A checkbox is only marked complete when the implementation has been compared with the source and the relevant tests pass. A scaffold does not count as completion.

## Current blockers
- The source is large and must be migrated module-by-module.
- SQL schema and all query behavior still need a dedicated pass.
- Some production/business rules are explicitly documented as open decisions in Repair; those must not be guessed.

## Next concrete work
1. Finish database/config foundation.
2. Port exact Jalali/text helper behavior with tests.
3. Port authentication, permissions and session semantics.
4. Extract and migrate route-by-route behavior from app.py.
5. Migrate templates/static assets without changing user-visible behavior.
6. Migrate production.py and its tests.
7. Migrate Excel import/export.
8. Validate the complete Go application against the source behavior.
