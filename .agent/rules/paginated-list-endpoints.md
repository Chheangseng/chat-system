---
name: paginated-list-endpoints
description: Enforce pagination by default on all collection/list REST API endpoints to prevent unbounded result sets and protect memory, network, and database performance.
---

## Paginated REST List Endpoints Rule

1. **Pagination Mandatory by Default:**
   - Every collection/list `GET` endpoint (and any search/filter endpoint returning multiple items) must return a paginated response by default.
   - Never return all matching records in a single unbounded response or allow an unlimited page size.

2. **Default & Maximum Page Bounds:**
   - Apply safe default values when pagination parameters are omitted (for example, default page `1` or cursor `null`, and a sensible default page size such as `20` or `25`).
   - Enforce a strict hard maximum on requested page size/limit (for example, `maxPageSize = 100`) and reject or clamp requests exceeding it consistently according to API standards.

3. **Standardized Pagination Metadata & Ordering:**
   - Return structured pagination metadata alongside the item list (such as `items`/`data`, `page`/`limit` or `nextCursor`/`hasMore`, and `total`/`totalPages` when appropriate).
   - Always enforce deterministic ordering (`ORDER BY id DESC` by default, or another unique/tie-breaking column when explicitly specified) so pages do not skip or duplicate rows across requests.

4. **When Unbounded / Non-Paginated Output Is Requested:**
   - If a requirement explicitly asks for all records or an export/stream without standard page limits, do not bypass bounds silently—confirm the requirement, or use a controlled streaming/export mechanism with explicit safeguards and rate/row limits.

5. **Definition of Done:**
   - Verify list query parameters have defaults and upper caps, ordering is deterministic, and pagination metadata matches the API contract.
   - Add or update tests covering default pagination, custom page sizes, and max-size boundary enforcement.