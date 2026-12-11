# Design

Status: **approved**

Implements [requirements.md](requirements.md).

## 1. Overview

```
            ┌─────────────────────────┐
client ───▶ │       zentry-grid       │ ───▶ upstream services
            │ auth · roles · limits   │
            │ proxy · circuit breaker │
            └──────┬───────────┬──────┘
                   ▼           ▼
              PostgreSQL     Redis
              users, roles   sessions, rate limits
```

One Go binary. A small echo service stands in for the upstreams in the local demo.

## 2. Layout

```
cmd/gateway/       entry point and the grant-admin command
cmd/echo/          demo upstream
internal/config/   environment variables and route file
internal/auth/     passwords, tokens, sessions, GitHub login
internal/store/    PostgreSQL queries and schema
internal/limit/    rate limiting
internal/proxy/    forwarding and circuit breakers
internal/server/   router, handlers, middleware, logs, metrics
```

## 3. API

| Method and path | Access | Purpose | Req. |
|---|---|---|---|
| `POST /auth/register` | public | Create account | R1 |
| `POST /auth/login` | public | Get token pair | R2, R3 |
| `POST /auth/refresh` | refresh token | Rotate token pair | R4 |
| `POST /auth/logout` | user | End session | R5 |
| `GET /auth/github/login` | public | Redirect to GitHub | R6 |
| `GET /auth/github/callback` | public | Get token pair | R6 |
| `PUT /admin/users/{id}/roles/{role}` | admin | Assign role | R9 |
| `DELETE /admin/users/{id}/roles/{role}` | admin | Remove role | R9 |
| `GET /healthz`, `GET /readyz` | public | Health | R14 |
| `GET /metrics` | separate port | Prometheus | R16 |
| configured prefixes | per route | Proxy | R10, R11 |

Errors are returned as `{"error": "message"}`.

## 4. Data

PostgreSQL, with the schema embedded in the binary and applied at startup:

- `users`: `id` (UUID), `email` (unique, lowercase), `password_hash` (null for GitHub accounts), `github_id` (unique, nullable), `created_at`.
- `user_roles`: `user_id`, `role` (`user` or `admin`), primary key on both.

Redis:

- `session:{id}`: user ID and hash of the current refresh secret, with expiry.
- `user_sessions:{user_id}`: IDs of the user's sessions.
- `rate:{subject}:{window}`: request counter, with expiry.

## 5. Authentication

- **Passwords:** 8 to 72 bytes (the bcrypt limit), cost 12. Login for an unknown email still runs a bcrypt comparison against a dummy hash.
- **Access token:** JWT signed with RS256, 15 minutes. Claims: `sub`, `sid`, `roles`, `iss`, `iat`, `exp`. Only RS256 is accepted. Each request also checks that session `sid` exists.
- **Refresh token:** `{session_id}.{random secret}`, 7 days. Only the hash is stored. Rotation is an atomic compare-and-replace; a secret that does not match deletes the session.
- **Role changes** delete all sessions of that user, so old roles stop working immediately.
- **First admin:** `gateway grant-admin <email>`, run by the operator. No default account or password exists.

### GitHub login

It is enabled only when its three variables are set.

1. `/auth/github/login` stores a random `state` in a short-lived HttpOnly cookie and redirects to GitHub.
2. The callback checks `state`, exchanges the code and reads the account ID and verified primary email.
3. A known `github_id` logs in. Otherwise a new user is created.
4. If the email already belongs to a password account, the response is 409. Accounts are not linked automatically, because email ownership is not verified at registration.

## 6. Gateway

Routes come from a JSON file:

```json
{
  "routes": [
    { "prefix": "/api/orders", "upstream": "http://orders:9000", "role": "user" }
  ]
}
```

- Prefixes cannot overlap the gateway's own paths. `admin` also satisfies `user`.
- `Authorization` and any client-sent `X-User-*` headers are removed. The gateway adds `X-User-ID` and `X-User-Roles`.
- **Rate limit:** fixed window in Redis, keyed by user ID, or by client IP on public auth endpoints. If Redis is unavailable, requests are rejected with 503.
- **Circuit breaker:** one per upstream and per gateway instance (`sony/gobreaker`). It opens after consecutive connection errors, timeouts or 502/503/504 responses, then allows one trial request after a cool-down.

## 7. Configuration

| Variable | Meaning |
|---|---|
| `DATABASE_URL`, `REDIS_URL` | Connections |
| `JWT_PRIVATE_KEY_FILE` | RSA key, generated locally by a script |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `GITHUB_REDIRECT_URL` | OAuth app |
| `ROUTES_FILE` | Route definitions |
| `HTTP_ADDR`, `METRICS_ADDR` | Listen addresses |
| `RATE_LIMIT_REQUESTS`, `RATE_LIMIT_WINDOW` | Limits |
| `UPSTREAM_TIMEOUT` | Time to wait for an upstream response |
| `BREAKER_FAILURES`, `BREAKER_COOLDOWN` | Circuit breaker |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | Optional; enable TLS 1.3 |

Secrets live in `.env`, which git ignores. `.env.example` lists the names without values.

## 8. Testing

- Unit tests for each package; gopter properties for tokens and rate limiting.
- Integration tests against real PostgreSQL and Redis containers, locally and in GitHub Actions.
- GitHub login is tested against a fake GitHub server, so CI needs no credentials.
