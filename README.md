# Marketplace API

Go API for the Odin marketplace, using Gin for HTTP routing and PostgreSQL for storage.

## Prerequisites

- **Go 1.27.1 or later**, as specified in `go.mod`, for local development.
- **PostgreSQL** accessible through `DATABASE_URL`, with the application schema initialized.
- **Make** to use the provided development commands.
- **Docker** with Linux containers for the Docker workflow. Go does not need to be installed on the host for this workflow.

## Environment setup

Copy the example configuration at the project root:

```sh
cp .env.exemple .env
```

In PowerShell, use `Copy-Item .env.exemple .env`.

Set `DATABASE_URL` to your PostgreSQL connection URL. `PORT` controls the local HTTP port:
the example sets it to `8081`, while the application defaults to `8080` when it is unset.

Authentication relies on JWTs validated by `authkit-go`:

- `AUTH_JWKS_URL` (required): URL of the JWKS exposed by the authentication service.
- `AUTH_ISSUER` (required): expected `iss` claim of the tokens.
- `AUTH_AUDIENCE` (optional): expected `aud` claim, `odin-api` by default.

## Local development

```sh
make run
```

With the example port, check liveness at `http://localhost:8081/health/live`, database readiness
at `http://localhost:8081/health/ready`, and API documentation at `http://localhost:8081/swagger/index.html`.
The agent catalog is available at `GET /api/v1/catalog/agents`.

Creating an agent (`POST /api/v1/catalog/agents`) requires an `Authorization: Bearer <token>` header.
The agent's `creator_id` is taken from the authenticated user, not from the request body.

Use `make fmt` to format all Go source files, including `internal/`, `make test` to run tests,
and `make vet` for static analysis.

## CI/CD

Chaque pull request est vérifiée automatiquement par GitHub Actions
(`.github/workflows/ci.yml`) :

- **lint** : `golangci-lint` (config commune à tous les repos Go dans `.golangci.yml`) ;
- **test** : `go build`, `go vet` et tous les tests unitaires (`go test -race`) ;
- **docker** : construction de l'image Docker, qui relance elle-même les tests.

Le merge dans `main` n'est possible que si ces checks sont verts. Les tests tournent
aussi à chaque `docker build` / `docker compose up --build` : une image ne se construit
pas si un test échoue (`--build-arg SKIP_TESTS=true` pour passer outre en debug).

En local : `make lint`, `make test`, et `make hooks` (une fois) pour que chaque
`git push` lance les mêmes contrôles. Tout est détaillé dans
[docs/PIPELINE.md](docs/PIPELINE.md).

## Docker development

The development image runs the API with Air for automatic rebuilds and restarts when Go files change.
It runs as the non-root user `app` (UID/GID `10001`).

Configure `.env` first, then build and start the container:

```sh
make docker-build
make docker-dev
```

The container always listens on port `8080`: `docker-dev` passes `-e PORT=8080`, overriding the
value supplied by `--env-file .env`. The host port comes from `PORT` in `.env` (`8081` in the example,
or `8080` if unset). With the example configuration, Docker publishes `8081:8080`.

```sh
curl http://localhost:8081/health/live
curl http://localhost:8081/health/ready
```

The source directory is mounted at `/app`, and a separate volume stores build output in `/app/tmp`.
On Linux, the mounted source must be readable by UID `10001` and its directories must be traversable.

`DATABASE_URL` and `AUTH_JWKS_URL` must be reachable from inside the container. With Docker Desktop, use
`host.docker.internal` instead of `localhost` when PostgreSQL or the authentication service runs on the host.
For services in other containers, use their service names and connect the containers to the same Docker network.
The `docker-dev` target does not create a database or join a custom network automatically.
