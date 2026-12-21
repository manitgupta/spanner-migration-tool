# Migration Core

Migration Core is the deterministic control plane for live data migrations to Cloud Spanner. It lives in an isolated Go module (`github.com/GoogleCloudPlatform/spanner-migration-tool/migration_core`) under `migration_core/` so its Go toolchain, dependencies, and CI remain completely independent from the root `spanner-migration-tool` CLI.

## Modes

> **Scaffold status:** Currently only `GET /api/v1/health` is served. The MCP endpoint, approval UI, task callbacks, and `--migrate-schema` DDL runner land in follow-up PRs.

The `migration-core` binary is structured around three modes:

- `--mode=core` (default): Serves `GET /api/v1/health` today; will serve the Migration Core MCP endpoint (`POST /mcp`), read-only status endpoints (`GET /api/v1/*`), and Cloud Tasks callbacks (`POST /internal/tasks/advance`).
- `--mode=approver`: Serves `GET /api/v1/health` today; will serve the separate IAP-protected human approval UI (`/approve/{token}`).
- `--migrate-schema`: Reserved for applying idempotent Spanner metadata DDL (`Migrations`, `Operations`, `PendingApprovals`, indexes, and `approver_role` FGAC grants) and exiting.

## Configuration

| Variable | Required | Default | Description |
|---|---|---|---|
| `CORE_SERVER_MODE` | No | `core` | `core` or `approver` (overridden by `--mode`) |
| `PORT` | No | `8080` | HTTP listen port |
| `CORE_PROJECT_ID` | Yes | `GOOGLE_CLOUD_PROJECT` | GCP project ID |
| `CORE_REGION` | No | `us-central1` | Default GCP region |
| `CORE_SPANNER_INSTANCE` | Yes | — | Spanner instance hosting the metadata DB |
| `CORE_SPANNER_DATABASE` | Yes | `CORE_SPANNER_METADATA_DB` | Spanner metadata database ID |
| `CORE_SPANNER_DATABASE_ROLE` | No | — | Optional FGAC Spanner database role (e.g. `approver_role`) |
| `CORE_APPROVAL_MODE` | No | `oob` | `oob` (IAP browser approval) or `boolean` (explicit opt-in fallback) |
| `CORE_APPROVER_BASE_URL` | When `core` + `oob` | — | Base URL of the IAP-protected approver service |
| `CORE_APPROVAL_TTL` | No | `15m` | Approval link TTL (`1m` to `24h`) |
| `CORE_REQUIRE_TWO_PERSON_APPROVAL` | No | `false` | Require `approved_by != initiated_by` |
| `CORE_IAP_AUDIENCE` | When `approver` | — | Expected Cloud IAP JWT audience |

## Development

```bash
cd migration_core
make lint
make test
make test-omni
make build
```
