# Purpose

Eventify is a **DevOps-first learning lab** designed to make all **12-Factor App** principles concrete, observable, and testable on a Go microservices stack.

## Why an Event Registration System?
The domain is intentionally minimal:
- **Admin** logs in with a stateless JWT and publishes events.
- **Attendees** view open events and register without creating an account.
- **Worker** delivers confirmation emails asynchronously via SMTP.

Keeping business logic thin prevents application complexity from obscuring operational fundamentals:
- Environment-driven configuration with fail-fast validation (Factor III).
- Attached backing services with clean adapter boundaries (Factor IV).
- Immutable container builds separated from runtime configuration (Factor V).
- Stateless horizontal scaling of both HTTP API and async workers (Factors VI & VIII).
- Graceful `SIGTERM` draining vs. `SIGKILL` redelivery (Factor IX).
- Structured JSON log streams to `stdout` (Factor XI).
- One-off `migrate` and `seed-admin` admin tasks from the same release image (Factor XII).

## Non-Goals
- Full user account/RBAC management or complex ticketing workflows.
- Heavy frontend SPA frameworks (UI uses static HTML/CSS/JS behind Nginx).
- Production cloud credentials for local runs (Mailpit provides a full local SMTP inbox).
