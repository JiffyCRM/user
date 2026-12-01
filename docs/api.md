# API Reference — User Service

## Transport

- Protocol: gRPC over HTTP/2
- Proto package: `user.v1`
- Proto file: `api/proto/user/v1/user.proto`
- Go package: `github.com/JiffyCRM/user/api/user/v1`
- Default port: `50053` (`GRPC_PORT`)
- Reflection: enabled
- Health: standard `grpc.health.v1.Health`, empty service name. The service
  reports `NOT_SERVING` when Postgres or `identity-link` is unreachable.
- Plaintext transport in v1; TLS/mTLS is not implemented

## Security boundary

`x-user-id` is self-asserted by the caller: the service does not verify a token,
signature, or claim set. Do not expose `:50053` outside a trusted network.
Deployments must put an authenticating gateway or private network in front of
the service and ensure only that gateway can set the header. mTLS is deferred
until a deployment requires it.

## Authentication metadata

Every RPC except the health service requires:

```text
x-user-id: <internal_id UUID>
```

The value is the internal user ID from `identity-link`, stored by the UI in
`session.user.id`. A server interceptor validates the UUID. Missing, empty,
duplicate, or malformed values return `Unauthenticated`.

The service trusts the caller network. It does not verify a signature, token,
or claim set in v1.

## Common conventions

All RPCs are unary. All timestamps are `google.protobuf.Timestamp` UTC values.

### Normalization and validation

| Field | Rules |
| --- | --- |
| `internal_id` | Valid non-nil UUID |
| user `name` | Trimmed, 1–100 characters, no control characters |
| `avatar_url` | Optional; trimmed, at most 2048 characters, no control characters |

Invalid inputs return `InvalidArgument`.

### gRPC status codes

| Code | Meaning |
| --- | --- |
| `OK` | Success |
| `InvalidArgument` | Failed validation or malformed UUID |
| `Unauthenticated` | Missing/invalid `x-user-id` |
| `PermissionDenied` | Caller is not the subject of the request |
| `NotFound` | User not found, or internal_id unknown to identity-link |
| `Aborted` | Concurrent modification conflict; retry the request |
| `Unavailable` | `identity-link` could not be reached during `UpsertUser` |
| `Internal` | Unexpected server/store error |

## RPC surface

`service UserService {`

- `rpc UpsertUser(UpsertUserRequest) returns (User)`
- `rpc GetUser(GetUserRequest) returns (User)`
- `rpc DeleteUser(DeleteUserRequest) returns (google.protobuf.Empty)`

`}`

### UpsertUser

Create or update a user profile. `internal_id` must match the authenticated
caller. The service verifies with `identity-link` that the user exists before
writing the profile; an unreachable identity service returns `Unavailable`.

### GetUser

Lookup a user profile by `internal_id`. Any authenticated caller may read any
user profile; the service does not enforce organization boundaries on reads in
v1. Reads are served from a short-lived in-process cache (`USER_CACHE_TTL`,
default 30s); writes and deletes invalidate the affected entry.

### DeleteUser

Soft-delete your own profile. `internal_id` must match the caller. Subsequent
`GetUser` calls return `NotFound`; a later `UpsertUser` for the same
`internal_id` restores the profile.

## Messages

### User

| Field | Type | Notes |
| --- | --- | --- |
| `internal_id` | string | Opaque UUID from identity-link |
| `name` | string | Profile display name |
| `avatar_url` | string | Optional avatar URL, empty when unset |
| `created_at` | Timestamp | |
| `updated_at` | Timestamp | |

## Data ownership

- Table `user`: `internal_id` (PK), `name`, `avatar_url`, `deleted_at`, timestamps.
- This service stores only profile fields plus the opaque `internal_id`. It
  never stores plaintext email, provider subject, or other PII.
- Emails and authentication remain in `identity-link`; this service only knows
  the opaque `internal_id`.
- Organizations and role assignments are owned by the `membership` service.