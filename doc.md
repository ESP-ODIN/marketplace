# Documentation API Marketplace & Registre ODIN

Ce document résume le fonctionnement de l'API Marketplace ODIN : connexion à la base managée Neon (PostgreSQL), architecture en couches, documentation Swagger, exposition des endpoints catalogue et du registre de packages pour le CLI, gestion d'erreurs normalisée et tests automatisés.

---

## 1. Stack Technique

* **Langage :** Go
* **Framework Web :** Gin (`[github.com/gin-gonic/gin](https://github.com/gin-gonic/gin)`)
* **Driver PostgreSQL :** pgx v5 (`[github.com/jackc/pgx/v5/pgxpool](https://github.com/jackc/pgx/v5/pgxpool)`)
* **Documentation API :** Swaggo (`[github.com/swaggo/gin-swagger](https://github.com/swaggo/gin-swagger)`, `[github.com/swaggo/files](https://github.com/swaggo/files)`)
* **Variables d'environnement :** godotenv (`[github.com/joho/godotenv](https://github.com/joho/godotenv)`)
* **Identifiants :** google/uuid (`[github.com/google/uuid](https://github.com/google/uuid)`)
* **Tests & Assertions :** testify (`[github.com/stretchr/testify/assert](https://github.com/stretchr/testify/assert)`)

---

## 2. Architecture & Flux de Données

Le projet respecte les principes de la Clean Architecture / Standard Go Layout :

* **Router** (`internal/router`) : achemine la requête et regroupe sous le préfixe `/api/v1`.
* **Handler** (`internal/handler`) : valide l'entrée (query/params/JSON), applique les DTOs et formate les erreurs CLI.
* **Service** (`internal/service`) : contient la logique métier, résout les versions et mappe les erreurs sentinelles.
* **Repository** (`internal/repository`) : exécute les requêtes SQL paramétrées (`pgxpool`).
* **Base Neon** : PostgreSQL managé.

### Rôle de chaque dossier :

* `config/` : chargement et validation des variables d'environnement (`.env`).
* `db/` : initialisation et gestion du pool de connexions PostgreSQL (`pgxpool.Pool`).
* `docs/` : spécifications OpenAPI générées par `swag` (`docs.go`, `swagger.json`, `swagger.yaml`).
* `internal/dto/` : structures d'entrée/sortie API, réponses standardisées et format d'erreur machine-readable (`CLIErrorResponse`).
* `internal/model/` : entités métier reflétant les tables (`Agent`, `AgentVersion`, `AgentReview`, `DownloadEvent`).
* `internal/repository/` : requêtes SQL directes (recherche partielle `ILIKE`, résolution des versions).
* `internal/service/` : règles métier et erreurs sentinelles (`ErrPackageNotFound`, `ErrVersionNotFound`).
* `internal/handler/` : contrôleurs HTTP (`CatalogHandler`, `PackageHandler`, `HealthHandler`).
* `internal/router/` : déclaration et organisation modulaire des routes (`health`, `catalog`, `packages`).
* `cmd/api/main.go` : injection des dépendances, configuration Swagger et démarrage du serveur.

---

## 3. Endpoints Implémentés

### Système & Santé

| Méthode | Route | Description | Statuts HTTP |
| --- | --- | --- | --- |
| `GET` | `/swagger/*any` | Interface interactive Swagger UI | 200 |
| `GET` | `/health/live` | Liveness probe (le serveur répond) | 200 |
| `GET` | `/health/ready` | Readiness probe (la base Neon est joignable) | 200, 503 |

### Catalogue Web (`/api/v1/catalog`)

| Méthode | Route | Description | Statuts HTTP |
| --- | --- | --- | --- |
| `GET` | `/api/v1/catalog/agents` | Liste tous les agents, du plus récent au plus ancien | 200, 500 |
| `GET` | `/api/v1/catalog/agents/{id}` | Détail d'un agent par son UUID | 200, 400, 404, 500 |
| `POST` | `/api/v1/catalog/agents` | Crée un nouvel agent via son DTO (409 si le nom existe déjà, 400 si le créateur est inconnu) | 201, 400, 409, 500 |
| `GET` | `/api/v1/catalog/creators/{id}/agents` | Agents enregistrés pour un créateur | 200, 400, 404, 500 |

### Registre de Packages CLI (`/api/v1/packages`)

| Méthode | Route | Description | Statuts HTTP |
| --- | --- | --- | --- |
| `GET` | `/api/v1/packages/search?q=<query>` | Recherche insensible à la casse sur nom et description ; renvoie tous les résultats, ou une liste vide si rien ne correspond ou si `q` est vide | 200, 500 |
| `GET` | `/api/v1/packages/{name}/{version}` | Métadonnées du package et de sa version (supporte `latest`) | 200, 404, 500 |
| `GET` | `/api/v1/packages/{name}/versions` | Toutes les versions d'un package, de la plus récente à la plus ancienne (avec `review_status`) | 200, 404, 500 |
| `POST` | `/api/v1/packages/check-updates` | Compare les versions installées par la CLI à la version `latest` (comparaison semver) ; packages inconnus dans `not_found` | 200, 400, 500 |
| `GET` | `/api/v1/packages/{name}/{version}/download` | Lien de l'archive (commit GitHub figé), `sha256` et manifeste ; compte le téléchargement (`download_event` + `downloads_count` en une transaction). Supporte `latest`, `?source=cli\|web`, en-tête `X-Odin-Install-Id` | 200, 400, 403, 404, 500 |
| `POST` | `/api/v1/packages/publish` | **JWT, créateur de l'agent uniquement.** Crée une version en `pending_review` à partir d'un commit précis (40 caractères ; branches et tags refusés), puis demande l'analyse au service security | 201, 400, 401, 403, 404, 409, 500 |
| `POST` | `/api/v1/packages/{name}/uninstall-telemetry` | Enregistre un événement `uninstall` dans `download_event` (source `cli`) | 204, 400, 404, 500 |

### Système (`/api/v1/system`)

| Méthode | Route | Description | Statuts HTTP |
| --- | --- | --- | --- |
| `GET` | `/api/v1/system/doctor-status` | État de l'API pour `odin doctor` : version, base joignable, latence | 200, 503 |

### Reviews (`/api/v1/agents/{agentId}/reviews`)

Lecture publique, écriture protégée par JWT (`Authorization: Bearer <token>`). Une seule review par utilisateur et par agent ; seul l'auteur peut modifier ou supprimer la sienne.

| Méthode | Route | Description | Statuts HTTP |
| --- | --- | --- | --- |
| `GET` | `/api/v1/agents/{agentId}/reviews` | Reviews d'un agent + note moyenne (public) | 200, 400, 404, 500 |
| `POST` | `/api/v1/agents/{agentId}/reviews` | Publie la review de l'utilisateur connecté | 201, 400, 401, 404, 409, 500 |
| `PATCH` | `/api/v1/agents/{agentId}/reviews/{reviewId}` | Modifie la note et/ou le commentaire (auteur uniquement) | 200, 400, 401, 403, 404, 500 |
| `DELETE` | `/api/v1/agents/{agentId}/reviews/{reviewId}` | Supprime la review (auteur uniquement) | 204, 400, 401, 403, 404, 500 |

---

## 4. Contrat d'Erreurs Spécifique CLI

Les routes sous `/api/v1/packages` renvoient une charge utile structurée afin de permettre au CLI ODIN de gérer les sorties de commandes et les codes de retour système.

Codes machines retournés :

* `PACKAGE_NOT_FOUND` : le nom du package n'existe pas en base (404).
* `VERSION_NOT_FOUND` : le package existe, mais la version spécifiée est introuvable (404).
* `INVALID_REQUEST` : corps de requête invalide (400).
* `ARTIFACT_NOT_AVAILABLE` : aucune archive n'est liée à cette version (404).
* `VERSION_REJECTED` : version rejetée par la revue de sécurité, téléchargement refusé (403).
* `NOT_AGENT_CREATOR` : seul le créateur de l'agent peut publier (403).
* `VERSION_ALREADY_EXISTS` : version déjà publiée, une version est immuable (409).
* `INTERNAL_SERVER_ERROR` : erreur inattendue ou indisponibilité base de données (500).

---

## 5. Configuration Requise (`.env`)

* `PORT=8081` (configuré par défaut pour éviter tout conflit avec le service `auth` du projet ODIN)
* `DATABASE_URL=postgres://<user>:<password>@<endpoint>.neon.tech/<dbname>?sslmode=require`

---

## 6. Démarrage Local & Tests

* Téléchargement et synchronisation des modules : `go mod tidy`
* Régénération des définitions Swagger : `swag init -g cmd/api/main.go`
* Lancement des tests automatisés : `go test -v ./...`
* Lancement du serveur API : `go run cmd/api/main.go`
* Swagger UI accessible sur : `

## Stockage des archives (MVP)

Décision du 03/12/2026 : une version pointe vers l'archive d'un **commit précis** du repo GitHub
(`https://github.com/<owner>/<repo>/archive/<sha>.tar.gz`), comme le champ `reference` d'un
`composer.lock`. Les branches et tags sont refusés car ils peuvent être déplacés après publication.
La CLI calcule le `sha256` de l'archive au `publish` et le vérifie au `download`.

Limites connues : si le repo est supprimé ou passé en privé, la version devient introuvable, et
GitHub ne garantit pas que ses archives restent identiques à l'octet près. Avant l'ouverture
publique, copier les archives dans un stockage objet (modèle npm).

## Service security

`publish` appelle `POST {SECURITY_API_URL}/agents/{id}/versions` avec le JWT de l'utilisateur et
l'id de la version comme `Idempotency-Key`. Si le service est injoignable, la publication réussit
quand même (`security.status = "unavailable"`) et la version reste en `pending_review`.
Sans `SECURITY_API_URL`, l'appel est ignoré (`security.status = "skipped"`).
