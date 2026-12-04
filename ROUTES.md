# API Routes

All authenticated routes require a valid JWT issued by the Auth service, sent as `Authorization: Bearer <token>`. The JWT is validated against the Auth service's JWKS endpoint.

Swagger UI is available at `/swagger/index.html` when the server is running.

---

## GET /api/v1/catalog/agents

List all agents in the marketplace.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "data": [...] }`. |
| `500 Internal Server Error` | Unexpected error. |

---

## GET /api/v1/catalog/agents/{id}

Get an agent by ID.

**Path parameters:**

| Param | Type | Rules |
| --- | --- | --- |
| `id` | string | Required. Valid UUID. |

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "data": { ... } }`. |
| `400 Bad Request` | Invalid UUID format. |
| `404 Not Found` | Agent not found. |
| `500 Internal Server Error` | Unexpected error. |

---

## POST /api/v1/catalog/agents (authenticated)

Create a new agent.

**Responses:**

| Status | Description |
| --- | --- |
| `201 Created` | Returns the created agent. |
| `400 Bad Request` | Invalid request body. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `500 Internal Server Error` | Unexpected error. |

---

## GET /api/v1/catalog/creators/{id}/agents

Get all agents by a creator.

**Path parameters:**

| Param | Type | Rules |
| --- | --- | --- |
| `id` | string | Required. Valid UUID. |

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "data": [...] }`. |
| `400 Bad Request` | Invalid UUID format. |
| `404 Not Found` | No agents found for this creator. |
| `500 Internal Server Error` | Unexpected error. |

---

## GET /api/v1/packages/search

Search packages.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns matching packages. |

---

## GET /api/v1/packages/{name}/{version}

Get a package by name and version.

**Path parameters:**

| Param | Type | Rules |
| --- | --- | --- |
| `name` | string | Required. Package name. |
| `version` | string | Required. Package version. |

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns the package. |
| `404 Not Found` | Package not found. |

---

## GET /api/v1/profiles/me/saved-agents (authenticated)

List the authenticated user's saved agents, newest first.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "data": [...] }`. Empty array if none. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `500 Internal Server Error` | Unexpected error. |

> **Note:** This endpoint is called by the social service when a user requests their bookmarks with `type=agents`.

---

## POST /api/v1/agents/{agentId}/bookmarks (authenticated)

Add an agent to the authenticated user's bookmarks (saves it to the `agent_save` table).

**Path parameters:**

| Param | Type | Rules |
| --- | --- | --- |
| `agentId` | string | Required. Valid non-nil UUID. |

**Responses:**

| Status | Description |
| --- | --- |
| `201 Created` | Returns the created bookmark (`user_id`, `agent_id`, `created_at`). |
| `400 Bad Request` | Invalid agent ID format. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `404 Not Found` | Agent does not exist. |
| `409 Conflict` | User already bookmarked this agent. |
| `500 Internal Server Error` | Unexpected error. |

---

## DELETE /api/v1/agents/{agentId}/bookmarks (authenticated)

Remove an agent from the authenticated user's bookmarks. **Idempotent**: always returns 204, whether the bookmark existed or not.

**Path parameters:**

| Param | Type | Rules |
| --- | --- | --- |
| `agentId` | string | Required. Valid non-nil UUID. |

**Responses:**

| Status | Description |
| --- | --- |
| `204 No Content` | Bookmark removed (or was not present). |
| `400 Bad Request` | Invalid agent ID format. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `500 Internal Server Error` | Unexpected error. |

---

## GET /api/v1/packages/{name}/versions

List every version of a package, newest first (used by the CLI). Each version includes its `review_status`.

**Path parameters:**

| Param | Type | Rules |
| --- | --- | --- |
| `name` | string | Required. Package name. |

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "name": "...", "count": n, "data": [...] }`. |
| `404 Not Found` | `PACKAGE_NOT_FOUND`. |
| `500 Internal Server Error` | Unexpected error. |

---

## GET /api/v1/packages/{name}/{version}/download

Return the archive link (a pinned GitHub commit), its `sha256` and the manifest, then count the download (`download_event` insert and `agent.downloads_count` increment in one transaction). Accepts `latest`. The CLI downloads the archive and checks the `sha256`.

**Query and headers:**

| Param | Type | Rules |
| --- | --- | --- |
| `source` | query | Optional. `cli` (default) or `web`. |
| `X-Odin-Install-Id` | header | Optional. Anonymous install ID, 255 characters max. |

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `download_url`, `sha256`, `size_bytes`, `review_status`, the manifest and `subdir` (the agent's folder inside the archive, omitted when the agent is at the repo root). |
| `400 Bad Request` | Invalid `source`. |
| `403 Forbidden` | `VERSION_REJECTED`: rejected by the security review. |
| `404 Not Found` | `PACKAGE_NOT_FOUND`, `VERSION_NOT_FOUND` or `ARTIFACT_NOT_AVAILABLE` (no archive linked). |
| `500 Internal Server Error` | Unexpected error. |

---

## POST /api/v1/packages/publish (authenticated)

Publish a new version of an existing agent. Only the agent's creator can publish. The archive is a pinned GitHub commit: branches and tags are rejected because they can move after publication. The version is created as `pending_review`, then submitted to the security service (`POST {SECURITY_API_URL}/agents/{id}/versions`, version ID as `Idempotency-Key`). If the security service is down, publishing still succeeds and `security.status` is `unavailable`.

**Body:**

| Field | Type | Rules |
| --- | --- | --- |
| `name` | string | Required. Existing agent name. |
| `version` | string | Required. Semver, no `v` prefix (`1.2.0`, `1.2.0-beta.1`). |
| `repo_url` | string | Required. `https://github.com/<owner>/<repo>`. |
| `commit_sha` | string | Required. Full commit SHA, 40 hex characters. |
| `sha256` | string | Required. Archive checksum computed by the CLI, 64 hex characters. |
| `subdir` | string | Optional. Folder of the agent inside the repo, for monorepos (e.g. `agents/doc-sync`): relative path, no `.` or `..` segment. Omitted = repo root. |
| `size_bytes`, `is_stable`, `changelog`, `manifest_toml`, `manifest_json` | | Optional. `is_stable` defaults to `true` unless the version is a pre-release. |

**Responses:**

| Status | Description |
| --- | --- |
| `201 Created` | Returns `{ "data": { version }, "security": { "status", "message" } }`. |
| `400 Bad Request` | `INVALID_REQUEST`, with the faulty field in `details.field`. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `403 Forbidden` | `NOT_AGENT_CREATOR`. |
| `404 Not Found` | `PACKAGE_NOT_FOUND`: create the agent first with `POST /catalog/agents`. |
| `409 Conflict` | `VERSION_ALREADY_EXISTS`: published versions are immutable. |
| `500 Internal Server Error` | Unexpected error. |

---

## POST /api/v1/packages/check-updates

Compare the CLI's installed packages with each package's `latest` version (semver comparison: `1.10.0` > `1.9.0`).

**Body:** `{ "packages": [{ "name": "...", "version": "1.0.0" }] }`, 200 packages max.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "count": n, "updates": [...], "not_found": [...] }`. |
| `400 Bad Request` | `INVALID_REQUEST`. |
| `500 Internal Server Error` | Unexpected error. |

---

## POST /api/v1/packages/{name}/uninstall-telemetry

Record an `uninstall` event in `download_event` (source `cli`).

**Body:** `{ "version": "1.0.0", "anonymous_id": "..." }`. `version` is required, `anonymous_id` optional.

**Responses:**

| Status | Description |
| --- | --- |
| `204 No Content` | Event recorded. |
| `400 Bad Request` | `INVALID_REQUEST`. |
| `404 Not Found` | `PACKAGE_NOT_FOUND` or `VERSION_NOT_FOUND`. |
| `500 Internal Server Error` | Unexpected error. |

---

## GET /api/v1/system/doctor-status

API status for `odin doctor`: API version, database reachability and latency.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | `{ "status": "ok", "api_version", "database": { "status": "up", "latency_ms" }, "server_time" }`. |
| `503 Service Unavailable` | Database unreachable, `status` is `degraded`. |

---

## GET /api/v1/agents/{agentId}/reviews

List an agent's reviews, newest first, with the average rating. Public.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "count": n, "average_stars": 4.5, "data": [...] }`. `average_stars` is `null` with no reviews. |
| `400 Bad Request` | Invalid agent ID format. |
| `404 Not Found` | Agent does not exist. |
| `500 Internal Server Error` | Unexpected error. |

---

## POST /api/v1/agents/{agentId}/reviews (authenticated)

Publish the authenticated user's review. One review per user and per agent.

**Body:** `{ "stars": 4, "comment": "..." }`. `stars` is required, 1 to 5. `comment` is optional, 5000 characters max.

**Responses:**

| Status | Description |
| --- | --- |
| `201 Created` | Returns `{ "data": { review } }`. |
| `400 Bad Request` | Invalid agent ID or body. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `404 Not Found` | Agent does not exist. |
| `409 Conflict` | User already reviewed this agent (use `PATCH`). |
| `500 Internal Server Error` | Unexpected error. |

---

## PATCH /api/v1/agents/{agentId}/reviews/{reviewId} (authenticated)

Update the rating and/or comment of a review. Only its author can update it. An empty comment removes it.

**Body:** `{ "stars": 5, "comment": "..." }`, at least one field.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Returns `{ "data": { review } }`. |
| `400 Bad Request` | Invalid IDs or body, or no field to update. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `403 Forbidden` | The review belongs to another user. |
| `404 Not Found` | Review not found for this agent. |
| `500 Internal Server Error` | Unexpected error. |

---

## DELETE /api/v1/agents/{agentId}/reviews/{reviewId} (authenticated)

Delete a review. Only its author can delete it.

**Responses:**

| Status | Description |
| --- | --- |
| `204 No Content` | Review deleted. |
| `400 Bad Request` | Invalid IDs. |
| `401 Unauthorized` | Missing or invalid JWT. |
| `403 Forbidden` | The review belongs to another user. |
| `404 Not Found` | Review not found for this agent. |
| `500 Internal Server Error` | Unexpected error. |

---

## GET /health/live

Liveness check.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Service is alive. |

---

## GET /health/ready

Readiness check.

**Responses:**

| Status | Description |
| --- | --- |
| `200 OK` | Service is ready. |
| `503 Service Unavailable` | Service is not ready. |
