---
trigger: glob
globs: backend/**/*.go
description: Clean, idiomatic error-handling architecture for Go Gin HTTP APIs (layer separation, AppError, centralized middleware).
---

# Go Gin Error-Handling Architecture

Follow these invariants across all Go backend domains, services, handlers, and middleware:

## 1. Layer Separation
- **Domain & service layers** must NEVER import or reference `*gin.Context` or `net/http` status codes. Accept `context.Context` and respect `ctx.Err()` where appropriate.
- **HTTP handlers** only bind/validate input, call the service, attach errors via `c.Error(err)`, and `return` immediately.
- Never write `c.JSON(...)` (or any response body) AND call `c.Error(err)` on the same execution path.
- Never pass a request-scoped `*gin.Context` into goroutines; pass `c.Request.Context()` (or a derived context) instead.

## 2. Domain & Application Errors
- Define domain sentinel errors (`var Err... = errors.New(...)`) alongside a structured `AppError` type in the platform layer with:
  - `Code string` (machine-readable error code, e.g. `ROOM_NOT_FOUND`, `VALIDATION_ERROR`)
  - `HTTPStatus int`
  - `Message string` (safe, public-facing message)
  - `Err error` (internal cause, omitted from JSON)
  - `Error() string` and `Unwrap() error` methods
- In the **service layer**:
  - Validate business invariants and map infrastructure/ORM errors (e.g. `gorm.ErrRecordNotFound`, unique constraint violations) to semantic `AppError` values.
  - Always wrap underlying causes with `%w` (never `%v` when preserving error chains) and include relevant operation context and entity IDs.

## 3. Centralized Error Middleware & Safe Responses
- Register a single Gin error-handling middleware that:
  1. Calls `c.Next()`.
  2. Checks `c.Writer.Written()` and `len(c.Errors) == 0` before writing a response.
  3. Inspects errors strictly via `errors.As` and `errors.Is` (never string-matching `err.Error()`).
- Normalize `validator.ValidationErrors` into a consistent `400 Bad Request` JSON response with structured field details.
- Log full internal error details (wrapped causes, stack/context) server-side.
- Return only sanitized public `code` and `message` fields to clients for `5xx` or unhandled errors—never leak raw DB, driver, or internal error strings.
