# Traceability

Each requirement and the automated check that demonstrates it. Tests live next to the code they test. Integration tests use real PostgreSQL and Redis.

| Req. | Check |
|---|---|
| R1 | `TestRegister`, `TestRegisterRejectsBadInput` (server); `TestHashPassword` (auth) |
| R2 | `TestRefreshTokenWorksOnce` (server); `TestTokenProperties` (auth) |
| R3 | `TestLoginFailuresLookTheSame` (server). The matching time comes from comparing against a dummy hash; no test measures it |
| R4 | `TestRefreshTokenWorksOnce` |
| R5 | `TestLogoutEndsOnlyThatSession` |
| R6 | `TestGitHubLoginCreatesOneAccount`, `TestGitHubLoginFailures` |
| R7 | `TestRegister` (default role) |
| R8 | `TestAdminRoutesRequireAdmin`, `TestProxyEnforcesAccess` |
| R9 | `TestAdminChangesRoles`, `TestRoleChangeErrors` |
| R10 | `TestParseRoutes`, `TestParseRoutesRejectsInvalid` (config) |
| R11 | `TestProxyForwardsIdentity` |
| R12 | `TestRateLimit` (server); `TestLimitProperties` (limit) |
| R13 | `TestCircuitBreakerIsolatesUpstreams` |
| R14 | `TestHealthEndpoints` |
| R15 | `TestRequestLogIsStructuredAndOmitsQuery`. Logs record only the method, path, status and duration |
| R16 | `TestMetrics` |
| Q1 | `TestTLSRequiresVersion13` |
| Q2 | `.github/workflows/ci.yml` |
| Q3 | `TestTokenProperties` (auth), `TestLimitProperties` (limit), both with gopter |

| Constraint | Check |
|---|---|
| C1 | Only free, open-source tools and images are used |
| C2 | `.gitignore` excludes `.env`, `keys/` and key files; tests generate their own keys and passwords |
| C3 | `TestLoad`, `TestLoadReportsMissingVariables`, `TestLoadRejectsInvalidValues` (config) |
| C4 | Reviewed by hand |
| C5 | `docker compose up` after `scripts/setup.sh` |
