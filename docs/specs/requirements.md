# Requirements

Status: **approved**

## 1. Purpose

zentry-grid is a single entry point for backend services. It authenticates users, authorizes requests by role, limits traffic and forwards each request to the right service.

## 2. Constraints

- C1. Every tool and service used is free of charge. No paid plans, trials or services that require a credit card.
- C2. No secrets in the repository: no passwords, keys, tokens or API credentials.
- C3. Environment-specific values and secrets come from environment variables or mounted files, never from source code. The service refuses to start if a required value is missing.
- C4. Code, comments, documentation and commit messages are written in English.
- C5. The whole system runs locally with one Docker Compose command.

## 3. Functional requirements

Each requirement is accepted when an automated test demonstrates it.

### Authentication

- R1. A user can register with an email and a password. Passwords are stored as bcrypt hashes (cost 12). A duplicate email is rejected.
- R2. A user can log in and receives a short-lived access token (JWT, RS256) and a refresh token.
- R3. A failed login returns the same response whether the email exists or not, with comparable response time.
- R4. A refresh token can be used once to obtain a new token pair. Reusing it revokes the session.
- R5. After logout, the session's access and refresh tokens are rejected.
- R6. A user can log in with GitHub (OAuth2).

### Authorization

- R7. Each user has one or more roles. A new user gets the `user` role.
- R8. Each protected route declares the role it requires. A missing or invalid token returns 401; an insufficient role returns 403.
- R9. An `admin` can assign and remove roles.

### Gateway

- R10. Routes (path prefix, upstream URL, required role) are defined in a configuration file.
- R11. Authenticated requests are forwarded upstream with the user's identity in headers. Identity headers sent by the client are discarded.
- R12. Requests over the rate limit receive 429 with `Retry-After`. Limits are shared across gateway instances.
- R13. After repeated failures of an upstream, its circuit opens and requests receive 503 until a trial request succeeds. Other upstreams are not affected.

### Operations

- R14. The service exposes liveness and readiness endpoints.
- R15. Logs are structured JSON and never contain passwords or tokens.
- R16. The service exposes Prometheus metrics for request count, latency and errors.

## 4. Quality requirements

- Q1. TLS 1.3 is the minimum version when TLS is enabled.
- Q2. CI runs build, tests, `golangci-lint` and `gosec` on every push and pull request.
- Q3. Property-based tests (gopter) cover token handling and rate limiting.

## 5. Technology

Go, chi, PostgreSQL (pgx), Redis, Zerolog, Prometheus, Docker Compose, GitHub Actions.

## 6. Out of scope

Kubernetes, OpenTelemetry tracing, Google login, permission-level access control, password reset, email verification and any web interface.
