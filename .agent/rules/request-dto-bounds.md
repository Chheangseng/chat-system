---
name: request-dto-bounds
description: Enforce explicit size and range limits on all API request DTOs, defaulting to database schema constraints and asking the user when schema or requirements are missing.
---

## Request DTO Validation & Bounds Rule

1. **Mandatory Upper Bounds on All Request DTOs:**
   - Every string, array/collection, and numeric field in a request DTO/schema must declare an explicit upper bound (and a lower bound or required rule when applicable).
   - Never allow unbounded strings or collections at the API boundary (for example, accepting 5,000+ characters when the database only stores 255).

2. **Default Validation Source (Database Schema First):**
   - If the user does not specify custom validation rules or field limits, derive DTO limits by default from the target database schema (column lengths, numeric types/precision, nullability, and collection/join constraints).
   - Account for encoding or formatting differences when relevant (such as UTF-8 byte length vs. character/rune count, or formatted strings with prefixes/separators).
   - If a DTO field is transformed or not persisted directly, state clearly how its limit relates to the database constraint.

3. **Missing Schema or Requirement Fallback:**
   - If neither a validation requirement nor a corresponding database schema/entity/migration definition exists in the codebase or prompt, **ask the user** for the expected limits before finalizing or guessing arbitrary bounds.
   - Do not silently invent permissive limits when the target storage or domain constraint is unknown.

4. **Fail Fast at the Boundary:**
   - Reject out-of-bounds payloads during DTO/schema validation before service logic or database writes execute.
   - Return structured validation errors identifying the offending field and constraint without exposing internal stack traces or raw database errors.

5. **Definition of Done:**
   - Verify DTO bounds against the database schema/migration/entity in the same change.
   - Add or update validation tests covering oversized/out-of-range inputs.