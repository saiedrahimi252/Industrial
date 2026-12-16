## 1.17.22 — 2026-12-16
- Replace the hand-built Warehouse Excel workbook with the exact committed `درخواست کالا از انبارFM040.xlsx` file as the master template. Export now fills only the date and six request-data rows; original merges, cell styles, dimensions, logo, signature blocks, and page setup come from the source workbook.
- Keep the committed master workbook untouched. Additional daily sheets are copied from the same master, including its embedded images; the export does not modify request data, database schema, permissions, or review workflow.

## 1.17.21 — 2026-12-16
- Match the Warehouse daily Excel export to the FM040 layout: retain all six request rows on every sheet and keep signature fields fixed in rows 13-14 even when fewer than six requests exist. Preserve the nine columns, compact quantities, daily grouping, logo, and A5 portrait layout.
- No request data, database schema, permissions, or review workflow changed.

## 1.17.20 — 2026-12-16
- Keep the daily Excel export in the dedicated Warehouse requests page and remove the browser-print action/route/template from this workflow. The Excel export remains date-grouped and keeps the existing FM040 columns and six-requests-per-worksheet layout.
- No request data, database schema, permissions, or review workflow changed.

## 1.17.19 — 2026-12-16
- Add an Excel download beside the existing daily Warehouse FM040 print link. Export the same date-filtered requests, at most six requests per worksheet, with the same nine columns, request/item details, statuses, deleted markings, notes, signature areas, A5 portrait print setup, and the authenticated company logo when it is PNG/JPG.
- Keep the existing browser print template, request data, database schema, permissions, and review workflow unchanged.

