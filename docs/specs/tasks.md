# Tasks

Status: **approved**

Implements [design.md](design.md). Tasks are done in order. A task is complete when its tests pass and the build is clean.

- [x] **1. Skeleton and CI.** Go module, configuration from environment variables, JSON logs, health endpoints, GitHub Actions running build, tests, `golangci-lint` and `gosec`. (C2, C3, R14, R15, Q2)
- [x] **2. Local environment.** Dockerfile, Docker Compose with PostgreSQL and Redis, RSA key script, complete `.env.example`. (C1, C5)
- [ ] **3. Accounts.** Database schema, registration, password hashing, default role. (R1, R7)
- [ ] **4. Sessions.** Login, access and refresh tokens, rotation, logout, token properties. (R2, R3, R4, R5, Q3)
- [ ] **5. Roles.** Authorization middleware, role administration, `grant-admin` command. (R8, R9)
- [ ] **6. Proxy.** Route file, forwarding, identity headers, demo upstream. (R10, R11)
- [ ] **7. Resilience.** Shared rate limiting with its properties, circuit breakers. (R12, R13, Q3)
- [ ] **8. GitHub login.** OAuth2 flow, tested against a fake GitHub server. (R6)
- [ ] **9. Operations.** Prometheus metrics, optional TLS 1.3. (R16, Q1)
- [ ] **10. Documentation.** README with setup, usage and API examples; check every requirement against its test.
