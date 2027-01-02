# Starter Go API

A modular Go REST API starter with Fiber, PostgreSQL, JWT authentication, and
S3-compatible storage. Includes user management, profile photo uploads, Swagger
documentation, and a Docker Compose setup for local development.

## Stack

- Go 1.27.5, Fiber v2, and GORM with PostgreSQL 16+
- JWT authentication with user and admin roles
- S3-compatible storage, with MinIO for local development
- Redis-backed login and registration rate limiting
- Swagger 2.0 documentation generated with Swag

Dependency versions are defined in [go.mod](go.mod). Development tool versions
are pinned in the [Makefile](Makefile).

## Quick start

Requires Go, Make, a POSIX-compatible shell, and Docker Compose v2 if running
services locally.

```sh
# First-time setup
cp envs/.env.example envs/.env
```

Edit `envs/.env` with your service settings and a random `JWT_SECRET` of at least
32 bytes. Then choose how to run the application:

**Local API with containerized services:**

```sh
make up-deps
make migrate-up
make run
```

**Everything in Docker:**

```sh
make up
make logs
```

The API checks the configured storage bucket at startup and attempts to create
it if missing.

Use `make down` to stop the stack while preserving volumes. If the MinIO image
cannot be downloaded, set `MINIO_IMAGE` to an accessible, trusted image or mirror.

| URL | Purpose |
| --- | --- |
| `http://localhost:4000` | API |
| `http://localhost:4000/swagger/index.html` | Swagger UI |
| `http://localhost:4000/swagger/doc.json` | Swagger specification |
| `http://localhost:4000/healthz` | Process liveness |
| `http://localhost:4000/readyz` | Database readiness |
| `http://localhost:9001` | MinIO console |

## Configuration

The application loads `envs/.env`; existing process environment variables take
precedence. Make passes the same file to Compose, which supplies internal service
hostnames to containers. See [envs/.env.example](envs/.env.example) for all settings.

| Variables | Purpose |
| --- | --- |
| `APP_PORT`, `APP_ENV` | HTTP port and application environment |
| `DB_*` | PostgreSQL connection and pool settings |
| `DB_AUTO_MIGRATE` | Apply schema setup at startup; default `true` |
| `JWT_SECRET`, `JWT_TTL_HOURS` | Signing secret and token lifetime |
| `REDIS_*` | Redis connection for login and registration rate limiting |
| `AWS_*` | Storage credentials, bucket, region, and endpoint |
| `AWS_PUBLIC_ENDPOINT` | Browser-accessible endpoint for signed photo URLs |
| `CORS_ORIGINS` | Allowed origins; empty disables CORS |
| `AUTH_IP_LIMIT` | Maximum login/register requests per IP and endpoint in 15 minutes (default `100`); the per-email limit is `10` |
| `REQUEST_TIMEOUT`, `SHUTDOWN_TIMEOUT` | Go durations; both default to `10s` |
| `SWAGGER_ENABLED` | Enable Swagger routes; default `true` |

For local MinIO, use `AWS_PUBLIC_ENDPOINT=http://localhost:9000`. Keep real
credentials out of version control and replace the example values before deployment.

## API

Protected routes require `Authorization: Bearer <token>`. Registration creates a
regular user; admin access must be granted separately. In Swagger UI, paste
`data.token` into Authorize without the `Bearer` prefix; Swagger adds it to
requests automatically. For curl, include the prefix yourself.

| Access | Method | Endpoint |
| --- | --- | --- |
| Public | POST | `/api/v1/auth/register`, `/api/v1/auth/login` |
| User | POST | `/api/v1/auth/change-password` |
| User | GET, PUT | `/api/v1/users/me` |
| User | POST | `/api/v1/users/upload-photo` |
| User | DELETE | `/api/v1/users/me/photo` |
| Admin | GET, POST | `/api/v1/admin/users` |
| Admin | GET, PUT, DELETE | `/api/v1/admin/users/{id}` |

Use Swagger for request schemas and interactive examples. JSON endpoints require
`Content-Type: application/json`. Updates retain omitted fields and reject null
or empty values. Email matching is case-sensitive; deleting a user is a soft delete.

Responses use a common envelope:

```json
{
  "status": true,
  "code": 200,
  "message": "Successfully retrieved users",
  "data": [],
  "meta": {
    "page": 1,
    "limit": 10,
    "total": 0,
    "total_pages": 0,
    "has_next": false,
    "has_previous": false
  }
}
```

`data` is always present, and `meta` appears only for paginated results. Send
The `status` field is always boolean: `true` for successful responses and `false`
for error responses.
Validation errors return HTTP 422 with details in `data.errors`.

User listing accepts `page` (default `1`), `limit` (default `10`, maximum `100`),
and `search`. Invalid bounds return 400; empty or out-of-range pages return `[]`.
Count and results share a database snapshot, ordered by `created_at DESC, id DESC`.
Concurrent updates return 409 when a record has changed; read it again before retrying.

For photos, upload multipart field `image`, then send the returned `image` key as
`photo` in a profile update. JPEG, PNG, and WebP files up to 5 MiB are accepted.
Responses include the stored `photo` key and a signed `photo_url`. Use the photo
DELETE endpoint to remove an attachment.
Unused temporary uploads under `temp/users/` are removed after eight days by a
daily cleanup task while the API is running. Promote an upload before that time.

## Project structure

```text
cmd/                 API and migration commands
internal/
  app/               Dependency wiring and application lifecycle
  config/            Environment configuration
  domain/            Entities and application errors
  dto/               Request and response models
  middleware/        Authentication, errors, and request contexts
  modules/           Auth and user handlers and services
  platform/          PostgreSQL repositories, Redis, and storage adapters
  routes/            Route registration
pkg/                 HTTP, JWT, and validation helpers
docs/                Generated Swagger assets
docker/              Container build configuration
```

To add a feature, create a module under `internal/modules`, wire its dependencies
in `internal/app`, and register its routes. Keep HTTP handling in handlers,
business rules in services, and database details in repositories.

## Migrations and development

Run `make migrate-up` to apply GORM schema setup and additive SQL migrations.
For managed deployments, apply migrations explicitly and set
`DB_AUTO_MIGRATE=false`. Add new SQL migrations under
`internal/platform/database/migrations`; do not rewrite deployed migrations.
The migration runner records each applied SQL file and its checksum in
`schema_migrations`, applies new files once in filename order, and rejects
changes to files already applied. Concurrent application instances serialize
migrations with a PostgreSQL advisory lock.
Schedule index changes appropriately for large tables.

| Command | Purpose |
| --- | --- |
| `make run` / `make dev` | Run the API or start hot reload |
| `make build` | Build `bin/starter-go` |
| `make test` | Run unit and handler tests with the race detector |
| `make check` | Check formatting, vet, lint, tests, Swagger, and build |
| `make swag` | Regenerate Swagger documentation |
| `make swagger-check` | Check generated documentation consistency |
| `make vuln` | Scan Go dependencies for vulnerabilities |
| `make test-integration` | Run PostgreSQL integration tests |
| `make help` | List all available commands |

Integration tests require an explicit `TEST_DATABASE_URL` pointing to a dedicated
database whose name ends in `_test`. They use an isolated schema and never fall
back to the application database. Verify storage uploads and signed URLs against
your configured S3 service separately.

## Deployment notes

- Fiber v2 request contexts expire on deadline or handler completion, not client disconnect.
- JWT claims are checked against the current user; password changes revoke previous tokens.
- Login and registration return 503 while Redis is unavailable; restart the API after Redis recovers if the initial connection failed.
- Database and object-storage writes are not one transaction; monitor cleanup failures.
- Configure TLS, rate limits, backups, and monitoring for your deployment. Disable Swagger when appropriate.
