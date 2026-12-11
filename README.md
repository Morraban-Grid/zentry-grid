# zentry-grid

A single entry point for backend services, written in Go. It authenticates users, authorizes requests by role, limits traffic and forwards each request to the right service.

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

## Features

- Registration and login with bcrypt passwords and RS256 access tokens (15 minutes).
- Single-use refresh tokens: reusing one revokes the session. Logout and role changes take effect immediately.
- Optional login with GitHub (OAuth2).
- Role-based access (`user`, `admin`), declared per route.
- Reverse proxy driven by a JSON route file. The user's identity reaches the upstream in `X-User-ID` and `X-User-Roles`; identity headers sent by clients are discarded.
- Rate limiting shared across instances through Redis, and one circuit breaker per upstream.
- Structured JSON logs without credentials, Prometheus metrics, health endpoints, optional TLS 1.3.

The design decisions are in [`docs/specs`](docs/specs): [requirements](docs/specs/requirements.md), [design](docs/specs/design.md), [tasks](docs/specs/tasks.md) and [traceability](docs/specs/traceability.md).

## Quick start

You need Docker with Compose, and `openssl`.

```sh
./scripts/setup.sh        # creates .env, a database password and keys/jwt.pem
docker compose up -d --build --wait
curl localhost:8080/readyz
```

`setup.sh` never overwrites existing values. `.env` and `keys/` are ignored by git.

## Try it

```sh
# Create an account and log in
curl -X POST localhost:8080/auth/register -d '{"email":"ana@example.com","password":"a-long-password"}'
curl -X POST localhost:8080/auth/login    -d '{"email":"ana@example.com","password":"a-long-password"}'
# -> {"access_token":"...","refresh_token":"...","token_type":"Bearer","expires_in":900}

# Call a protected route; the demo upstream echoes the identity it received
curl -H "Authorization: Bearer $ACCESS_TOKEN" localhost:8080/api/orders

# Rotate the tokens, then log out
curl -X POST localhost:8080/auth/refresh -d '{"refresh_token":"'"$REFRESH_TOKEN"'"}'
curl -X POST -H "Authorization: Bearer $ACCESS_TOKEN" localhost:8080/auth/logout
```

### The first administrator

No default account exists. After registering, the operator promotes an account from the command line:

```sh
docker compose exec gateway gateway grant-admin ana@example.com
```

An administrator can then manage roles. Log in again afterwards, because role changes end the user's sessions:

```sh
curl -X PUT    -H "Authorization: Bearer $ADMIN_TOKEN" localhost:8080/admin/users/$USER_ID/roles/admin
curl -X DELETE -H "Authorization: Bearer $ADMIN_TOKEN" localhost:8080/admin/users/$USER_ID/roles/admin
```

### Login with GitHub (optional)

1. Create an OAuth app at <https://github.com/settings/applications/new>. Use `http://localhost:8080/auth/github/callback` as the redirect URI.
2. Put the client ID and secret in `.env` (`GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`) and restart: `docker compose up -d`.
3. Open <http://localhost:8080/auth/github/login> in a browser.

If the GitHub email already belongs to a password account, the login is refused with 409: accounts are not linked automatically because emails are not verified at registration.

## API

| Method and path | Access | Purpose |
|---|---|---|
| `POST /auth/register` | public | Create an account |
| `POST /auth/login` | public | Get a token pair |
| `POST /auth/refresh` | refresh token | Rotate the token pair |
| `POST /auth/logout` | user | End the session |
| `GET /auth/github/login`, `GET /auth/github/callback` | public | Login with GitHub |
| `PUT`, `DELETE /admin/users/{id}/roles/{role}` | admin | Assign or remove a role |
| `GET /healthz`, `GET /readyz` | public | Liveness and readiness |
| `GET /metrics` | port 9090 only | Prometheus metrics |
| configured prefixes | per route | Proxy to the upstream |

Errors are returned as `{"error": "message"}`. Over-limit requests get `429` with `Retry-After`; an upstream with an open circuit gets `503`.

## Routes

Routes are defined in [`routes.json`](routes.json):

```json
{ "routes": [ { "prefix": "/api/orders", "upstream": "http://echo:9000", "role": "user" } ] }
```

Prefixes cannot overlap each other or the gateway's own paths. An `admin` also satisfies `user`.

## Configuration

The gateway refuses to start if a required variable is missing.

| Variable | Meaning |
|---|---|
| `DATABASE_URL`, `REDIS_URL` | Connections |
| `JWT_PRIVATE_KEY_FILE` | RSA private key (2048 bits or more), created by `setup.sh` |
| `ROUTES_FILE` | Route definitions |
| `HTTP_ADDR`, `METRICS_ADDR` | Listen addresses |
| `RATE_LIMIT_REQUESTS`, `RATE_LIMIT_WINDOW` | Requests allowed per window, for example `100` and `1m` |
| `UPSTREAM_TIMEOUT` | Time to wait for an upstream response |
| `BREAKER_FAILURES`, `BREAKER_COOLDOWN` | Consecutive failures that open a circuit, and how long it stays open |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `GITHUB_REDIRECT_URL` | Optional; enable GitHub login |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | Optional; serve HTTPS with TLS 1.3 as the minimum version |

`compose.yaml` sets the non-secret values. Secrets come from `.env`.

## Development

```sh
./scripts/test.sh      # starts PostgreSQL and Redis and runs every test
```

Integration tests need `TEST_DATABASE_URL` and `TEST_REDIS_URL`; the script sets them. Without them, those tests are skipped locally and fail in CI. GitHub login is tested against a fake GitHub server, so no credentials are needed.

CI runs the build, the tests, `golangci-lint` and `gosec` on every push and pull request.

## License

[MIT](LICENSE)
