## 1.17.20 — 2026-12-16
- Keep the daily Excel export in the dedicated Warehouse requests page and remove the browser-print action/route/template from this workflow. The Excel export remains date-grouped and keeps the existing FM040 columns and six-requests-per-worksheet layout.
- No request data, database schema, permissions, or review workflow changed.

## 1.17.19 — 2026-12-16
- Add an Excel download beside the existing daily Warehouse FM040 print link. Export the same date-filtered requests, at most six requests per worksheet, with the same nine columns, request/item details, statuses, deleted markings, notes, signature areas, A5 portrait print setup, and the authenticated company logo when it is PNG/JPG.
- Keep the existing browser print template, request data, database schema, permissions, and review workflow unchanged.

## 1.17.18 — 2026-12-16
- Preserve the active application section on the company-logo settings page: opening and saving the logo from Warehouse keeps the dedicated Warehouse header; opening it from Maintenance keeps the Maintenance header.
- No logo storage, upload validation, permissions, Warehouse requests, or maintenance workflows changed.

## 1.17.17 — 2026-12-16
- Format requested and issued quantities in the Warehouse request list without forced trailing decimal zeros (for example, 1 instead of 1.000 and 2.5 instead of 2.500). Keep stored numeric values and all non-Warehouse displays unchanged.

## 1.17.16 — 2026-12-15
- Change the daily Warehouse FM040 print output to compact A5 portrait layout; render multiple generated forms sequentially in order without forced duplicate copies.
- Reduce the request-status column, remove the report-type field, and set the requester unit to «تعمیرات».
- Move the company logo to the right side of the header and the document information/title toward the left; preserve request and item data, statuses, and signatures.
- No warehouse request data, database schema, permissions, or review workflow changes.

## 1.17.15 — 2026-12-15
- Separate the daily Warehouse FM040 print item details into dedicated columns for item description, item code, requested quantity, unit, usage location, and issued quantity.
- Keep each request on one row; align multiple items vertically across the corresponding columns, and preserve request number, requester, overall status, deleted-item markings, reviewer notes, company logo, six requests per sheet, daily grouping, and signature blocks.
- No warehouse request data, database schema, permissions, or review workflow changes.

## 1.17.14 — 2026-12-15
- Rework only the daily Warehouse FM040 print table so each request occupies one row: request number, requester, all item details, warehouse issue information, and overall request status appear together without a separate request-summary row.
- Keep multiple requested items inline in the same request row, preserve deleted-item markings and reviewer notes, and retain the company logo, six requests per sheet, daily grouping, and signature blocks.
- No warehouse request data, database schema, permissions, or review workflow changes.

## 1.17.13 — 2026-12-15
- Rebuild the all-device FM107 workbook in code with the two-level grouped headers, right-to-left layout, print area, landscape A4 setup, and repeated header rows; no external Excel template is required at runtime.
- Embed the authenticated company's PNG/JPG/SVG logo in the document header when a company logo is configured.
- Correct the 21-column mapping, use natural ordering for numeric device codes before alphanumeric codes, and add explicit passport fields for central goods code, cutting/hydraulic energy, and oil consumption.
- Add additive SQL Server columns and editable passport fields for the new FM107 data, preserving existing passport values and existing energy-consumption data.
- Add tests for exact column mapping, grouped layout, print settings, and logo embedding.

## 1.17.12 — 2026-12-15
- Fix FM107 all-device Excel cell ordering so worksheet cells are serialized in ascending column order.
- Leave the central goods code and unsupported energy subfields blank instead of copying unrelated device codes or guessing energy categories; retain only the directly matching "سایر انرژی" value.

## 1.17.11 — 2026-12-15
- Add an «خروجی اکسل همه دستگاه‌ها» action to the device list. Export all company devices, including devices without a completed passport, using the FM107 column set; values come from the tenant's device and machine_passport tables.
- Keep the existing single-device passport export unchanged. The oil-consumption and separated energy subfields are blank where no corresponding structured field exists in the current Industrial schema.

## 1.17.10 — 2026-12-15
- Format requested and issued quantities in the daily Warehouse FM040 print form without forced trailing decimal zeros (for example, 3 instead of 3.000 and 3.5 instead of 3.500). Keep the underlying quantities unchanged.

## 1.17.9 — 2026-12-15
- Improve the daily Warehouse FM040 print layout: show each request number and requester as a clearly separated two-column subheader immediately above that request's item rows.
- Rename the document-level aggregate label to report type, avoiding confusion with each individual request number. Preserve six requests per sheet, shared company logo, item columns, and signature blocks.

## 1.17.8 — 2026-12-15
- Add an administrator-only company logo settings page with one-time upload and replacement for PNG, JPG, and sanitized SVG files (maximum 5 MB).
- Store each company's logo persistently under the server data directory (or CMMS_DATA_DIR override), keyed by company ID; serve it through the authenticated company session so shared navigation and print templates use the same logo.
- Apply the shared logo to maintenance and Warehouse headers, the FM073 8D form, the FM111 print form, and the daily Warehouse FM040 print form. No tenant database schema or request/maintenance workflow changes.
- Add image validation and SVG active-content rejection tests. GitHub Actions validation is required before merge; production upload/browser verification and deployment have not been performed.

## 1.17.7 — 2026-12-15
- Refine daily Warehouse printing to match the supplied FM040 form: one document header and one shared two-level table header per sheet, with the original requester/warehouse column grouping and signature area.
- Display each request number and requester as a separator row within the shared table; retain all item rows and the existing six-requests-per-sheet pagination.
- Change only the print presentation and application version; request data, database schema, permissions, and warehouse workflow are unchanged. Automated CI and browser print-layout verification are pending; no deployment has been performed.

## 1.17.6 — 2026-12-15
- Add daily Warehouse request printing for all requesters together, grouped by Jalali request date. Each printed A4 landscape sheet contains up to six requests; additional requests for the same day continue on separate sheets.
- Add a print action for each day to the Warehouse request list and a print-only form modeled on the supplied FM040 form, including its document/revision/date fields, requester and item details, warehouse issue quantities, signature areas, and a recreated G4I/seal mark based on the supplied scan.
- Printing is restricted to users with warehouse review permission. No request data, database schema, review workflow, or soft-delete behavior is changed.
- Added unit tests for six-request pagination and combining different requesters on the same day. Automated CI and production browser/SQL Server verification are pending; no deployment has been performed.

## 1.17.5 — 2026-12-15
- Render each Warehouse request as exactly one table row. Show the request-level status in that same row and list all requested items, their individual warehouse responses, and administrator item actions together inside the items cell. Remove the separate request-summary row that previously duplicated request number/requester/date.
- Preserve per-item review, soft-delete, issued-quantity, notes, and deleted-item visibility behavior. No database schema or request workflow changes.
- Automated CI and production SQL Server/browser verification are pending; no production deployment has been performed.

## 1.17.4 — 2026-12-14
- Convert Warehouse request-item deletion to soft delete: preserve item and request records, record deletion timestamp and administrator identity, and render deleted rows dimmed with a «حذف‌شده» label.
- Keep deleted rows visible to the requester and Warehouse reviewers; prevent further review or repeat deletion of a deleted row. Exclude deleted rows from active request status and fulfillment calculations. Keep the request header and mark it deleted when no active items remain.
- Add tenant-database-safe schema compatibility columns through idempotent SQL checks. Automated CI and SQL Server/browser runtime verification are pending; no production deployment has been performed.

## 1.17.3 — 2026-12-14
- Remove the Warehouse material-request menu from the shared maintenance header. Warehouse requests remain accessible through the dedicated Warehouse header only; other maintenance and oil/consumables navigation is unchanged.
- Bump the application version to 1.17.3. Automated CI and production browser/server verification are pending; no deployment has been performed.

## 1.17.2 — 2026-12-13
- Add an administrator-only delete action for individual Warehouse request item rows. The server enforces the admin role independently of button visibility.
- Delete only the selected item; if it was the last item, remove its now-empty request header. Otherwise recalculate the parent request status from the remaining items in the same transaction.
- Add CSRF-protected POST handling and keep non-admin users unable to invoke the delete endpoint directly. Production SQL Server/browser verification and deployment have not been performed.

## 1.17.1 — 2026-12-13
- Give the Warehouse section its own dedicated header template instead of reusing the maintenance navigation header.
- Keep only the company identity, Warehouse navigation, signed-in user, section switcher, and logout in Warehouse pages; leave the shared maintenance header unchanged.
- Replace the Warehouse requests page header include with the dedicated Warehouse header. Production deployment and browser/runtime verification have not been performed.

## 1.17.0 — 2026-12-13
- Add a separate Warehouse section with per-user permissions to create material requests and review/answer them.
- Let maintenance users search the existing parts catalog and device list by code or name, submit multiple requested items with quantities and a selected usage device, and see a server-generated, read-only Jalali request date.
- Let warehouse reviewers mark each line available/unavailable and record the actual issued quantity and notes. Requests are stored per company database; inventory balances are not changed.
- Match the existing application navigation and page styling. Automated CI and SQL Server/browser runtime checks are required; no production deployment has been performed.

## 1.16.43 — 2026-12-13
- Add a separate per-user permission for the FM111 monthly inspection plan in the user access editor.
- Hide the FM111 navigation link and reject direct URL requests unless the user has the explicit `repair.fm111` permission; administrators retain access. Existing preventive/maintenance permissions remain unchanged.
- Add authorization regression tests. Production deployment and Windows Server/browser/SQL Server runtime verification have not been performed.

## 2026-12-13 — Editable FM111 production planning fields (Industrial 1.16.41)
- Made only the three production-coordination fields editable in the monthly FM111 plan: proposed production date, proposed production time, and notes. Device name/code, preventive operation, scheduled visit date, estimated-work-hours placeholder, and machine-state columns are not editable.
- Added tenant-database persistence for each month's draft and immutable finalized snapshot. Saving a draft preserves the three entered values when the automatically generated schedule refreshes; finalizing locks the month and displays the saved snapshot rather than live schedule rows.
- Added Jalali date and 24-hour time validation, including Persian/Arabic time digits, and a focused time-validation test.
- No production deployment or Windows Server/browser/SQL Server runtime verification has been performed. Automated CI must pass before merge.

## 2026-12-13 — Match monthly inspection plan to printed FM111 form (Industrial 1.16.40)
- Reworked the monthly plan page to follow the FM111 paper layout and exact column order: row, machine, device code, preventive operation, date, estimated work hours, machine state (stopped / running), proposed production date/time, and notes.
- Automatically populate the machine, code, operation group, and scheduled due date from the active monthly inspection schedule. Leave planning-only fields blank for production/maintenance coordination and handwritten completion on the printed form.
- Added the document code/revision header, monthly selector, print-friendly A4 landscape layout, and the required production-coordination note. No operational schedule data or inspection calculations are changed.

## 2026-12-13 — One-minute floor for zero-downtime historical MTTR (Industrial 1.16.39)
- For historical months that contain failures but have exactly zero recorded downtime, use one minute per failure when calculating the historical MTTR baseline. This prevents zero historical averages and zero-derived MTTR thresholds.
- Keep the failure-weighted historical MTTR calculation. Months without failures remain excluded.
- Use the original recorded downtime for MTBF and leave current-period downtime, source records, passport fallback, and all other calculations unchanged.
- Added a regression test for two failures with zero recorded downtime. Automated tests and GitHub Actions must be checked; no production deployment or server verification has been performed.

## 2026-12-13 — Failure-weighted historical MTTR (Industrial 1.16.38)
- Corrected the historical MTTR baseline to divide total historical downtime by total historical failures across months with failures. This weights each month by its failure count instead of giving every month equal weight.
- Preserved the existing MTBF monthly-average calculation, historical month/year eligibility, passport fallback, report thresholds, and all unrelated behavior.
- Updated the regression test: 10 downtime hours across 2 failures plus 9 hours across 1 failure now yields 19/3 = 6.33 hours, not the unweighted 7 hours.
- Automated tests and GitHub Actions status must be checked; no production deployment or server verification has been performed.

## 2026-12-13 — MTTR passport fallback for devices without historical baseline (Industrial 1.16.37)
- Preserved the existing historical MTTR target/acceptance calculation for devices with a historical MTTR baseline.
- For devices without historical MTTR data, derive target MTTR from passport target downtime / target failure count, and acceptance MTTR from passport accepted downtime / accepted failure count.
- Missing, invalid, or zero-divisor passport inputs display as "—"; MTTR status is evaluated against passport thresholds only when both are valid. MTBF calculation remains unchanged.
- Applied the same fallback to the MTBF/MTTR Excel export and clarified the report hint.
- Added unit tests for the CO001 example (2 hours target, 2.5 hours acceptance), missing values, zero divisors, and status boundaries.
- GitHub Actions and production runtime verification are pending.

# Changelog

## 1.16.36 — 2026-12-12
- Added a configurable inspection discipline (برق، مکانیک، هر دو) to each device-passport checklist item and saved templates.
- Recommendations use the passport selection; electrical and mechanical schedules have independent identities and forms filter to the selected discipline plus items marked هر دو. Existing visit history is preserved; legacy component rows default to هر دو. Production database/browser verification and deployment remain pending.

## 1.16.35 — 2026-12-12
- Fixed the maintenance-recommendations page generating component links with `components=<id>`, which restricted a periodic visit to one component. Component-triggered recommendations now open the full device checklist; the form still filters components by the selected preventive/predictive type. Recurring-failure visits remain explicitly targeted.
- Added a regression test proving a component recommendation containing component ID 97 does not add a `components` query parameter. Production SQL Server/browser verification and deployment have not been performed.

## 1.16.34 — 2026-12-12
- Open a component-triggered periodic inspection as a full-device visit so the form displays and records every configured component eligible for the selected inspection type, rather than only the one component that triggered the schedule. Keep the schedule ID tied to its original due item; recurring-failure visits remain targeted to the exact fault. Add regression tests for both URL behaviors.

## 1.16.33 — 2026-12-12
- Fix the preventive inspection list to stop interpreting zero-valued legacy checklist columns as faults. Build the “needs follow-up” summary from saved component inspection results and targeted fault results in notes; show only “نیاز به بررسی”, “نیاز به تعمیر”, and “خرابی بحرانی”. Load component outcomes for the 500 visible visits in one parameterized query, and show a neutral message when no follow-up result was recorded. Historical columns and records remain untouched.


## 1.16.32 — 2026-12-12
- Remove the fixed 14-item legacy checklist from preventive visit creation and editing. New visit records no longer accept legacy checklist flags; editing an existing visit leaves its historical flags unchanged.
- Remove generic baseline items and profile-only guesses from offline preventive checklist generation. Only controls supported by actual completed failure/repair history are generated; no matching history means no generated items.

## 1.16.31 — 2026-12-12
- Correct the department-flag regression fixture to include the component reference in the failure description, matching the production rule that a component must have linked failure/repair history before receiving an inspection recommendation.

## 1.16.30 — 2026-12-12
- Apply gofmt to the preventive-inspection regression tests after CI flagged trailing whitespace. No behavior change; the underlying failure-scoped scheduling correction is in 1.16.29.

## 1.16.29 — 2026-12-12
- Stop generating automatic component inspection recommendations when no matching failure/repair history exists; classify matching component visits from saved department flags or the component, failure, and completed-work descriptions, keeping electrical and mechanical visits separate (or both when both are evidenced).
- Remove the generic six-month whole-device fallback that opened the fixed 14-item manual checklist. Recurring-failure recommendations remain targeted; existing inspection records and completed schedule history are not deleted.
- Add regression tests for unrelated/no-history components and electrical/mechanical/both classification. Production SQL Server/browser verification and deployment remain pending.

## 1.16.28 — 2026-12-12
- Refresh the tenant's preventive-inspection schedule from current recommendations whenever the FM111 monthly plan is opened, so the printed plan does not depend on the daily background sync or first visiting the recommendations page. Return an explicit error instead of silently showing stale or empty data when synchronization fails. Production SQL Server/browser verification and deployment remain pending.

## 1.16.27 — 2026-12-12
- Add an automatic monthly FM111 preventive-inspection plan page. It reads active device inspection schedules for the selected Jalali month, includes device/component/discipline/type/interval/status details, and provides a print-friendly table with fields for responsible person, signature, and notes. Production database and server deployment were not performed.

## 1.16.26 — 2026-12-12
- Show targeted recurring-fault inspection results as their own item/status table on the visit detail page. Extract the saved result lines from visit notes, preserve free-form notes, and suppress the unrelated 14-item legacy checklist for these targeted visits. Existing inspection records remain unchanged.

## 1.16.25 — 2026-12-11
- Strengthen the MTTR/MTBF report header locking: keep all 17 header cells sticky inside the results scroll area, isolate the scroll container, and override shared table overflow/collapse rules that can interfere with sticky positioning. Preserve horizontal scrolling and leave the 8D history table unchanged.

## 1.16.24 — 2026-12-11
- Keep the MTTR/MTBF report table header visible while its rows scroll vertically; preserve horizontal scrolling for the wide table.

## 1.16.23 — 2026-12-11
- Read failure-count and downtime targets and acceptance limits directly from each device passport fields `hadaftedadkharabi`, `pazireshtedadkharabi`, `hadafzamantavaghof`, and `pazireshzamantavaghof`. Display all four values in the MTTR/MTBF report and Excel export without deriving or recalculating them. Keep historical MTTR/MTBF target logic unchanged.


## 1.16.22 — 2026-12-11
- Apply gofmt to the automatic key-equipment calculation after CI identified excess blank lines left by removing the old exact-name counter. No behavior change.

## 1.16.21 — 2026-12-11
- Apply required gofmt formatting to the similar-machine regression tests after CI flagged extra blank lines. No behavior change; the underlying matching correction remains versioned in 1.16.20.

## 1.16.20 — 2026-12-11
- Correct similar-machine counting: devices must share the alphabetic device-code prefix and at least half of the smaller set of meaningful device-name tokens. This correctly groups examples such as MG001 «ولتی گیج 1» and MG002 «مولتی گیج 2», without grouping devices based only on a shared code prefix.
- Preserve manually overridden machine-count fields, all other criteria, score weights, and classification thresholds. Add regression tests for matching and non-matching device families.

## 1.16.19 — 2026-12-11
- Automatically populate the five approved key-equipment criteria from existing company data: exact-name machine count, average gap between accidental failures (MTBF), accumulated accidental-failure downtime, repeated-failure request count, and machine age from commissioning date (falling back to manufacture date).
- Preserve manually overridden criteria and all other criteria; keep the existing score weights and classification thresholds unchanged. Recalculate the existing score/classification only when an automatically derived criterion changes.
- Run the calculation when the key-equipment page or Excel export is opened; add focused tests for thresholds, MTBF gaps, passport-date precedence, and legacy downtime parsing. Production database/browser verification and deployment remain pending.

## 1.16.18 — 2026-12-11
- Restore the legacy Key Equipment and Substitute Equipment section in Industrial, reusing the existing SQL Server tables and permission key. Restore the original 11 weighted criteria, automatic classification, manual replacement/contractor fields, initial Excel-template seeding, and three-sheet Excel export.
- Add the page to the repair navigation and register its protected routes. Add the original Repair workbook as the embedded Excel template.
- Automated build/tests and production SQL Server/browser verification are pending; this version has not been deployed.

## 1.16.17 — 2026-12-10
- Keep MTTR/MTBF status neutral as «بدون خرابی» when the selected period has zero failures; do not compare the text value against historical numeric thresholds.
- Apply the same status calculation to the on-screen report and Excel export; add regression tests for no-failure and actual-breach cases.

## 1.16.16 — 2026-12-10
- Apply required gofmt formatting to the MTTR/MTBF 8D period-history implementation and regression tests; no behavior change.



## 1.16.15 — 2026-12-10
- Scope saved FM 073 / 8D reports to the selected MTTR/MTBF date range using inclusive Jalali-period overlap; multi-month reports now retain all matching monthly forms.
- Reuse an existing form for the same device, metric, and exact period; block duplicate inserts/updates and show saved forms even when the current period is within acceptance.
- Add an explicit «در حال بررسی / تکمیل‌شده» workflow state and display each saved form's period and state in the report history.
- Add tests for inclusive boundaries, monthly-to-annual overlap, invalid/empty periods, and report-key separation.


## 1.16.14 — 2026-12-10
- Sort grouped maintenance inspection recommendations by Jalali due date, oldest first; keep undated rows at the end and preserve existing order for equal dates.
- Add a regression test for chronological sorting.


## 1.16.13 — 2026-12-10
- Merge recurring-failure inspection recommendations per device, inspection type, and discipline; retain separate electrical and mechanical visits.
- Use the latest due date across grouped faults and show every fault in one inspection form. Completing the form closes every included schedule in one transaction while preserving each schedule row as history.
- Add regression coverage for grouping by device/type/discipline and latest-date selection.


## 1.16.12 — 2026-12-09
- Close a recurring-failure inspection recommendation after its matching device/fault/discipline inspection is completed. Preserve the completed schedule as history; a later breakdown occurrence reopens a fresh recommendation.
- Add regression tests for completed inspections on/after the latest failure and for later failures remaining eligible.

## 1.16.11 — 2026-12-09
- Compact recurring-failure inspection forms: show the exact fault title and one adjacent dropdown containing only «سالم»، «نیاز به تعمیر»، and «خرابی بحرانی». Remove the extra per-fault notes field; retain the overall device status and visit description fields.

## 1.16.10 — 2026-12-09
- Generate a dedicated inspection URL for every maintenance recommendation. Recurring-failure rows now pass the exact fault target, failure scope, discipline-specific schedule ID, and notes instead of opening the generic whole-device checklist.
- Synchronize and resolve the active persisted failure schedule before rendering the recommendation link; ordinary component and whole-device links retain their intended scope.


## 1.16.9 — 2026-12-09
- Render recurring-failure inspection schedules as a single targeted fault checklist instead of falling back to the full-device legacy checklist when no device component ID exists.
- Save the targeted item's status and notes with the inspection record; keep ordinary manual whole-device inspections unchanged.


## 1.16.8 — 2026-12-09
- Use the latest completed repair for the entire device as the shared baseline for every component, electrical, mechanical, whole-device, and recurring-fault inspection recommendation.
- Keep a later recorded inspection as the baseline; otherwise any newer completed repair resets all inspection schedules, even when it repaired a different component.
- Stop requiring matching fault/component wording to recognize a device-wide repair. Add regression tests for cross-component and cross-discipline schedule resets.

## 1.16.7 — 2026-12-09
- Apply the required Go formatting cleanup to the latest-repair maintenance recommendation change; no scheduling behavior changed.

## 1.16.6 — 2026-12-09
- Rebase component, recurring-fault, and whole-device inspection dates on the latest relevant completed repair when it is newer than the existing inspection/fault baseline.
- Search full completed-repair history for recurring fault families so a repair older than the 12-month recurrence window can still reset the next due date.
- Add regression tests proving older faults do not create stale due dates after a newer completed repair.

## 1.16.5 — 2026-12-09
- Fix SQL Server `BIT` scanning for `dbo.data.is_completed` by reading it as Go `bool`; preserve the completed-status fallback.
- Add regression tests for completed and incomplete repair records, including status fallback.

## 1.16.4 — 2026-12-09
- Build recurring-failure discipline from the repair request's saved `barghi` and `mekanik` fields; a request marked both creates two independent inspection streams, and unselected requests remain unclassified.
- Base recurrence counts on actual breakdown requests, not component inspection statuses. Completed repair end dates now postpone the next recurrence interval.
- Apply adaptive component intervals using actual matching breakdown counts and healthy inspection streaks; duplicate discipline schedules use separate source identities.
- Add regression tests for electrical/mechanical/both/unknown department selections and completed-repair rescheduling.

## 1.16.3 — 2026-12-09
- Separate maintenance recommendations into electrical, mechanical, and «نیازمند تعیین نوع» groups. Ambiguous descriptions are not forced into either discipline.
- Calculate recurring-failure patterns independently per discipline; include discipline in component grouping, CSV exports, and visible recommendations.
- Prefix automatically scheduled inspection titles with the discipline while preserving the existing preventive/predictive visit workflow.
- Add regression tests for classification ambiguity and electrical/mechanical group separation.

## 1.16.2 — 2026-12-09
- Rebuild the in-app FM 073 / 8D form to follow the 13-section structure of the original workbook’s first sheet.
- Keep completion, editing, persistence, and browser printing inside the application; no Excel export or secondary sheets are included.

## 1.16.1 — 2026-12-09
- Add editable FM 073 / 8D problem reports for devices whose MTTR exceeds acceptance or whose MTBF falls below acceptance.
- Store reports per company and device, retain the failed metric snapshot, and provide print-friendly A4 output.

## 1.16.0 — 2026-12-09
- Completed repairs now move the inspection baseline only for the matching device component, using the repair end date when that component name appears in the fault description or completed-work report.
- Unrelated component repairs, open/in-progress requests, and records without a valid repair end date leave the component's existing inspection baseline unchanged.
- Added regression tests for matching and non-matching repair descriptions.

## 1.15.9 — 2026-12-09
- Start the inspection schedule background worker after master tenant database initialization to avoid a startup race.
- Rebase automatic device inspection scheduling on the merged 1.15.7 maintenance fixes.

## 1.15.7 — 2026-12-08
- Include breakdown records marked as either unexpected (`etefaghi`) or repeated (`tekrary`) in recurring-maintenance analysis.
- Normalize common Persian operator aliases for water-soap/coolant failures, tool-gripper sensor failures, and tool-changer failures before fuzzy matching, while keeping these fault families separate.
- Remove generic words such as «خرابی» and «سیستم» before fallback similarity matching to reduce unrelated clusters.
- Add regression tests using the CNC007/EMAG5 description variants supplied for coolant, gripper sensor, and tool changer failures.

## 1.15.6 — 2026-12-08
- شناسایی همه گروه‌های خرابی مشابه در سوابق هر دستگاه، بدون وابستگی به ذکر نام جزء چک‌لیست در شرح خرابی.
- ایجاد ردیف مستقل برای هر گروه تکراری و محاسبه تاریخ بازدید از آخرین وقوع به‌علاوه میانگین فاصله واقعی همان گروه؛ گروه‌های مختلف روی هم اثر نمی‌گذارند.
- حفظ فاصله پایه ۶/۱۲ ماهه اجزای چک‌لیست و حذف اتصال حدسی خرابی‌ها به اجزا؛ رکوردهای هم‌تاریخ فقط یک وقوع محسوب می‌شوند.
- افزودن آزمون برای چند گروه مستقل، فاصله‌های ۴۰ و ۶۰ روزه و حداقل دو تاریخ متمایز.


## 1.15.5 — 2026-12-08
- اصلاح محاسبه فاصله پایه برحسب ماه تقویمی واقعی؛ فاصله‌های تکرارشونده همچنان دقیقاً برحسب روز محاسبه می‌شوند و فقط وقتی از فاصله پایه کوتاه‌تر باشند جایگزین آن می‌شوند.
- آزمون‌های فاصله پایه ۶ و ۱۲ ماهه بر اساس تاریخ تقویمی واقعی تکمیل شدند.

## 1.15.4 — 2026-12-08
- اصلاح زمان‌بندی اجزای دستگاه بر اساس فاصله واقعی خرابی‌های مشابه؛ تشخیص شباهت از همان آستانه ۷۲٪ منطق ثبت خرابی تکراری استفاده می‌کند.
- فاصله بازدید مورد دارای خرابی تکراری از میانگین فاصله وقوع‌های همان خرابی برحسب روز محاسبه و تاریخ بعدی از آخرین وقوع همان خرابی تعیین می‌شود.
- در نبود سابقه تکرار مشابه، فاصله پایه هر جزء (مانند ۶ یا ۱۲ ماه) حفظ می‌شود و خرابی یک جزء فاصله سایر اجزا را تغییر نمی‌دهد.
- نمایش و خروجی CSV فاصله پیشنهادی را با واحد واقعی روز یا ماه نشان می‌دهند؛ آزمون‌های مستقل برای فاصله‌های ۴۰ و ۶۰ روز اضافه شدند.

## 1.15.3 — 2026-12-08
- کوتاه‌سازی ستون پیشنهاد زمان‌بندی به «خلاصه بازدید»؛ گروه‌های اجزای دستگاه با عبارت «بازدید دوره‌ای اجزای دستگاه» و ردیف‌های کل دستگاه با «کل دستگاه» نمایش داده می‌شوند. جزئیات کامل موارد در فرم ثبت بازدید حفظ شده‌اند.

## 1.15.2 — 2026-12-08
- قالب‌بندی نهایی کد گروه‌بندی بازدیدها مطابق gofmt؛ منطق عملکردی تغییر نکرده است.

## 1.15.1 — 2026-12-08
- گروه‌بندی موارد بازدید دارای دستگاه، تاریخ پیشنهادی و فاصله بازدید یکسان در فهرست زمان‌بندی؛ هر گروه فقط یک ردیف دارد.
- دکمه ثبت بازدید گروهی، فقط همه موارد همان گروه را در فرم نمایش می‌دهد و نتایج هر مورد را جداگانه ذخیره می‌کند.
- خروجی CSV همچنان جزئیات تک‌تک موارد را حفظ می‌کند.

# Changelog

## 1.15.0 — 2026-12-08
- اصلاح تولید چک‌لیست آفلاین PM: حذف کپی مستقیم شرح خرابی‌ها و تبدیل سوابق تکمیل‌شده به کنترل‌های پیشگیرانه کوتاه و موضوعی.
- جداسازی درخواست‌های باز از تحلیل سوابق تعمیرات؛ فقط رکوردهای دارای شرح کار انجام‌شده به‌عنوان سابقه تکمیل‌شده استفاده می‌شوند.
- محدودسازی پیشنهادها به حداکثر ۱۵ مورد، ادغام موضوعات تکراری و جلوگیری از تکرار موارد موجود در چک‌لیست دستگاه.

## 1.14.0 — 2026-12-08
- رفع خطای دریافت فهرست پیشنهادی در درخواست‌های چندبخشی با پردازش صحیح فرم پیش از خواندن داده‌ها.
- افزودن امکان انتخاب بین افزودن موارد چک‌لیست هوشمند و جایگزینی کامل موارد فعال دستگاه؛ سوابق بازدیدهای قبلی حفظ می‌شوند.
- اعتبارسنجی و حذف موارد خالی و تکراری در فهرست پیشنهادی پیش از ثبت.


## 2026-12-13 — FM111 planning fields editable (Industrial 1.16.42)
- Extended the monthly FM111 plan so estimated work hours and machine state (stopped / running) are editable alongside proposed production date, time, and notes.
- Persisted both fields in tenant-specific monthly plan items, including finalized snapshots; added idempotent SQL Server column migrations for existing FM111 tables.
- Added validation for numeric estimated hours (0–999.99, Persian/Arabic digits accepted) and the two supported machine states.
- GitHub Actions must pass before merge. Production deployment and Windows Server/browser/SQL Server runtime verification have not been performed.
