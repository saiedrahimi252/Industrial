# Industrial CMMS: AI Implementation Roadmap

This document is the working plan for the AI coding agent. Implement the roadmap one item at a time, only after the user explicitly approves that specific item. Before each change, state that the repository being changed is `saiedrahimi252/Industrial`. Do not modify the old `game` repository.

## Project constraints
- This is the Go application in `saiedrahimi252/Industrial`.
- Preserve the existing separation between the central/master database and each company's operational database. Do not merge databases or silently migrate company data.
- Keep changes small and focused. Inspect relevant handlers, templates, schemas, and permissions before changing code.
- Do not claim a change is tested unless tests/builds were actually run. When repository-only editing is all that is possible, state that server deployment and runtime checks remain pending.
- Protect destructive operations with authorization, confirmation, audit logs, and safe failure handling.
- Never expose passwords, session secrets, connection strings, or other credentials in UI or logs.
- The user wants to progress through the work one feature at a time. Do not implement the whole roadmap in one commit.
- **NON-NEGOTIABLE VERSIONING GATE:** Never commit or finish an approved code correction or feature change until all three are done in the same change/commit series: (1) increment `Current` in `internal/version/version.go` using semantic versioning, (2) add a dated entry for that exact new version at the top of `CHANGELOG.md`, and (3) verify that the company-selection page displays the central version constant. This applies to every code change, including templates, scripts that ship with the app, SQL/schema changes, tests accompanying a fix, and UI-only changes. Before every commit, explicitly compare the changed files against the base commit and verify the version/changelog updates. If either is missing, stop and fix it before committing. **Only exception:** a change whose entire purpose is changing the HTTP listening port/address; it must not change application behavior otherwise. If a port change is bundled with any other change, bump the version normally. A CI version-check workflow must pass before a pull request is considered ready. **Exception:** changes that only adjust the HTTP listening port/address (including the default `HTTP_ADDR`) do not require a version bump or a `CHANGELOG.md` entry. If a port adjustment is bundled with another code fix or feature, version that other change as usual. Use semantic versioning for versioned changes: patch for bug fixes/small corrections (e.g. `1.0.0` → `1.0.1`), minor for backward-compatible features (e.g. `1.0.0` → `1.1.0`), and major for breaking changes (e.g. `1.0.0` → `2.0.0`). The version shown in the company-selection page must come from the central version constant, not a hard-coded template value.

## Roadmap: master administrator area before company selection

The master administrator area must be separate from a company's regular application area. It should manage the system across companies while keeping each company's operational data isolated.

### 1. Master dashboard
- Show total companies, active companies, total users, and per-company request counts where data is available.
- Show application/service and database connectivity status without exposing secrets.
- Show server disk free space and a low-space warning when a reliable server-side source is available.
- Show recent important events and backup status.
- Do not fabricate metrics when data is unavailable.

### 2. Company management
- List all companies and their active/inactive state.
- Create, edit, and deactivate companies.
- Show each company's database configuration status without revealing credentials.
- Show company user counts and recent operational activity where available.
- Provide an explicit, audited action for the master administrator to enter a company, and a safe way to return to master administration.
- Do not permanently delete a company or its data as part of routine deactivation.

### 3. Global user administration
- List users by company and allow filtering.
- Create/edit/deactivate users and reset access through a secure flow.
- Assign roles and permissions with least-privilege defaults.
- Keep company administrators limited to their own company.
- Audit privileged changes; never display stored password hashes or secrets.

### 4. Backup and recovery
- Display latest backup time, status, and file size for each company when these can be verified.
- Provide a manual backup action and configurable scheduled backups.
- Record backup failures and report them clearly.
- Provide a documented and protected restore workflow with confirmation and pre-restore backup.
- Never overwrite or delete a backup silently. Test restore procedures separately from normal production use.

### 5. Security and audit
- Record successful/failed logins and privileged actions.
- Provide searchable audit history across companies with strict master-admin authorization.
- Show active sessions and provide safe session revocation if supported by the session design.
- Protect all state-changing requests against CSRF and validate methods/inputs.
- Avoid logging passwords, session cookies, or secrets.

### 6. Global settings and maintenance
- Provide safe settings for notifications and general application behavior.
- Show application version and update status if reliably available.
- Display database/service health without allowing casual destructive database operations.
- Keep connection credentials and session secrets in environment/configuration, never in source control or UI.

## Implementation order
1. Review the existing master login, company selection, master company handlers, templates, database schema, and authorization.
2. Build the master dashboard using only data already available and clearly identify any schema/API work needed.
3. Improve company management.
4. Add global user administration.
5. Add backup status and controlled backup operations.
6. Add audit/security views.
7. Add general settings and maintenance status.
8. Test authorization boundaries, company data isolation, error paths, and the Go build after each approved feature.

## Current requested configuration
- The default Go HTTP listening address should be `:8080`.
- `HTTP_ADDR` environment variable must continue to override the default.
- Changing the source default does not automatically update an already-built server executable, Windows service environment, firewall, or reverse proxy. Verify those separately during deployment.
