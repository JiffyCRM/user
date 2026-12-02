# user — JiffyCRM user microservice

Go + gRPC + pgx service that owns user profiles (`internal_id`, `name`,
optional `avatar_url`) and soft deletes.

## Data ownership

- Table `user`: `internal_id` (PK), `name`, `avatar_url`, `deleted_at`, timestamps.
- Stores only opaque `internal_id` from `identity-link` plus profile fields; no plaintext email or PII.
- `DeleteUser` is a soft delete; `GetUser` only returns active profiles.
- Organizations and role assignments are owned by the `membership` service.

## Transport

- Protocol: gRPC over HTTP/2
- Proto package: `user.v1`
- Proto file: `api/proto/user/v1/user.proto`
- Go package: `github.com/JiffyCRM/user/api/user/v1`
- Default port: `50053` (`GRPC_PORT`)
- Reflection: enabled
- Health: standard `grpc.health.v1.Health`

## RPC surface

| RPC | Description |
| --- | --- |
| `UpsertUser` | Create/update a user profile (name + avatar URL); `internal_id` must match the caller |
| `GetUser` | Lookup a user profile by `internal_id` (TTL-cached) |
| `DeleteUser` | Soft-delete your own profile; `internal_id` must match the caller |

## Auth

Every RPC except health requires `x-user-id` gRPC metadata (the opaque
internal user ID from `identity-link`). The header is self-asserted, so this
service must only be reachable from a trusted network or an authenticating
gateway; v1 uses plaintext gRPC without TLS/mTLS.

## Configuration

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `DATABASE_URL` | yes | — | Postgres DSN for the `user` database |
| `IDENTITY_LINK_ADDR` | yes | — | gRPC address of `identity-link`, e.g. `localhost:50051` |
| `GRPC_PORT` | no | `50053` | gRPC listen port |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, or `error` |
| `USER_CACHE_TTL` | no | `30s` | `GetUser` cache TTL; `0` disables caching |

The server exits at startup if `DATABASE_URL` or `IDENTITY_LINK_ADDR` is missing.

## Run

```powershell
# local postgres and identity-link (compose requires an HMAC secret of >= 32 bytes)
$env:IDENTITY_LINK_HMAC_SECRET="replace-with-at-least-32-random-bytes"
docker-compose up -d postgres identity-link

# migrations
$env:DATABASE_URL="postgres://user:user@localhost:5435/user?sslmode=disable"
go run ./cmd/migrate up

# server
$env:IDENTITY_LINK_ADDR="localhost:50051"
go run ./cmd/server
```

### Smoke test

`UpsertUser` verifies the caller exists in `identity-link`, so create the
identity first (via identity-link's `GetOrCreate` RPC) and reuse the returned
`internal_id`:

```powershell
make build-cli
.\bin\user-cli.exe --user-id <internal_id> upsert --name "Alice" --avatar-url "https://example.com/a.png"
.\bin\user-cli.exe --user-id <internal_id> get
.\bin\user-cli.exe --user-id <internal_id> get --id <other_internal_id>
.\bin\user-cli.exe --user-id <internal_id> delete
```

After `delete`, `GetUser` returns `NotFound`; upserting the same `internal_id`
again restores the profile.

## Test

```powershell
go test ./internal/service/... -count=1 -v   # unit (no Docker)
# integration needs Docker or TEST_DATABASE_URL:
go test ./internal/store/... -count=1 -v
```

## Commands

| Target | Purpose |
| --- | --- |
| `make generate` | Regenerate proto stubs |
| `make migrate` | Apply DB migrations |
| `make test` | Run all tests |
| `make run` | Start the gRPC server |
| `make build` | Build binary |
| `make docker-build` | Build container image |

## Related services

- `identity-link` — source of `internal_id` (email → ID resolution)
- `membership` — organizations, roles, permissions, invitations
- `overview` — shared Compose stack and service catalog