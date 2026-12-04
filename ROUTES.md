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
