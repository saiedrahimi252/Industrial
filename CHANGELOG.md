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

