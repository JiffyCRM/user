# JiffyCRM User Service — Dev Log (Condensed)

**Purpose**: Owns user profiles — `internal_id`, `name`, optional `avatar_url`,
and timestamps. No orgs, roles, auth, or PII.

**Data Model**: Single `user` table with `internal_id` (PK), `name`,
`avatar_url`, `deleted_at`, timestamps. No `org_id`.

**gRPC API**: Three RPCs — `UpsertUser` (caller must match), `GetUser` (any
authenticated caller, TTL-cached), `DeleteUser` (soft-delete, caller must match).
Auth via `x-user-id`.

**Design Decisions**: No org_id (multi-org via membership). No user_member
(roles in membership). Self-upsert only. Open profile reads for authenticated
callers. Dedicated DB. Identity-link existence check on upsert.

**Migrations**: 001 creates the final profile-only schema. 002 is a retained
no-op for databases that already applied the old Organization migration. 003
adds `avatar_url` and `deleted_at`. 004 re-applies profile field
constraints for databases that already ran earlier versions.

**Layout**: Proto in `api/proto/`, generated stubs in `api/`, handlers in
`internal/service/`, store in `internal/store/`, migrations embedded.

**Run Locally**: `docker-compose up -d postgres`, `go run ./cmd/migrate up`,
`go run ./cmd/server` on :50053 with `DATABASE_URL` and `IDENTITY_LINK_ADDR`.

**Observability**: gRPC request logs include a request ID; basic in-process
metrics are emitted by the health loop. Health reports NOT_SERVING when Postgres
or identity-link is unreachable.

**Testing**: Unit tests in `internal/service`, `internal/auth`, `internal/config`,
`internal/identitylink`, `internal/server`, `internal/migrate`, `internal/store`,
`cmd/cli`. Integration tests in `internal/store` with testcontainers.

**Related Services**: identity-link (ID source), membership (orgs/roles),
overview (Compose), UI (calls via x-user-id).

**Future**: Consider removing the no-op 002 migration after all environments
have been reset; add paginated `ListUsers` only if a UI need appears.
