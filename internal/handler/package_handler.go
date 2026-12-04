package handler

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/service"
)

type PackageHandler struct {
	service    service.AgentService
	pkgService service.PackageService
}

func NewPackageHandler(s service.AgentService, pkg service.PackageService) *PackageHandler {
	return &PackageHandler{service: s, pkgService: pkg}
}

// Search godoc
// @Summary      Rechercher des packages
// @Description  Recherche un package par mot-clé (retourne une liste vide si aucun mot-clé fourni)
// @Tags         packages
// @Produce      json
// @Param        q    query     string  false  "Terme de recherche"
// @Success      200  {object}  dto.PackageSearchResponse
// @Failure      500  {object}  dto.CLIErrorResponse
// @Router       /packages/search [get]
func (h *PackageHandler) Search(c *gin.Context) {
	query := c.Query("q")

	results, err := h.service.SearchPackages(c.Request.Context(), query)
	if err != nil {
		c.JSON(http.StatusInternalServerError, dto.CLIErrorResponse{
			Code:    "INTERNAL_SERVER_ERROR",
			Message: "erreur lors de la recherche sur le registre",
		})
		return
	}

	c.JSON(http.StatusOK, dto.PackageSearchResponse{
		Count: len(results),
		Data:  results,
	})
}

// GetByNameAndVersion godoc
// @Summary      Détail d'un package et sa version
// @Description  Récupère les informations d'un package et sa version pour le CLI
// @Tags         packages
// @Produce      json
// @Param        name     path      string  true  "Nom du package"
// @Param        version  path      string  true  "Version semver ou 'latest'"
// @Success      200      {object}  dto.PackageDetailResponse
// @Failure      404      {object}  dto.CLIErrorResponse
// @Failure      500      {object}  dto.CLIErrorResponse
// @Router       /packages/{name}/{version} [get]
func (h *PackageHandler) GetByNameAndVersion(c *gin.Context) {
	name := c.Param("name")
	version := c.Param("version")

	agent, agentVer, err := h.service.GetPackageVersion(c.Request.Context(), name, version)
	if err != nil {
		if errors.Is(err, service.ErrPackageNotFound) {
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{
				Code:    "PACKAGE_NOT_FOUND",
				Message: "le package spécifié n'existe pas",
				Details: map[string]any{
					"name": name,
				},
			})
			return
		}

		if errors.Is(err, service.ErrVersionNotFound) {
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{
				Code:    "VERSION_NOT_FOUND",
				Message: "la version demandée n'existe pas pour ce package",
				Details: map[string]any{
					"name":    name,
					"version": version,
				},
			})
			return
		}

		c.JSON(http.StatusInternalServerError, dto.CLIErrorResponse{
			Code:    "INTERNAL_SERVER_ERROR",
			Message: "erreur interne lors de la récupération du package",
		})
		return
	}

	c.JSON(http.StatusOK, dto.PackageDetailResponse{
		Agent:   *agent,
		Version: *agentVer,
	})
}

// ListVersions godoc
// @Summary      Lister les versions d'un package
// @Description  Renvoie toutes les versions d'un package, de la plus récente à la plus ancienne (utilisé par la CLI)
// @Tags         packages
// @Produce      json
// @Param        name  path      string  true  "Nom du package"
// @Success      200   {object}  dto.PackageVersionsResponse
// @Failure      404   {object}  dto.CLIErrorResponse
// @Failure      500   {object}  dto.CLIErrorResponse
// @Router       /packages/{name}/versions [get]
func (h *PackageHandler) ListVersions(c *gin.Context) {
	name := c.Param("name")

	versions, err := h.pkgService.ListVersions(c.Request.Context(), name)
	if err != nil {
		if errors.Is(err, service.ErrPackageNotFound) {
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{
				Code:    "PACKAGE_NOT_FOUND",
				Message: "le package spécifié n'existe pas",
				Details: map[string]any{
					"name": name,
				},
			})
			return
		}

		log.Printf("ERROR [PackageHandler.ListVersions]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.CLIErrorResponse{
			Code:    "INTERNAL_SERVER_ERROR",
			Message: "erreur interne lors de la récupération des versions",
		})
		return
	}

	c.JSON(http.StatusOK, dto.PackageVersionsResponse{
		Name:  name,
		Count: len(versions),
		Data:  versions,
	})
}

// CheckUpdates godoc
// @Summary      Vérifier les mises à jour des packages installés
// @Description  Compare les versions installées par la CLI avec la version "latest" de chaque package (comparaison semver). Les packages inconnus sont listés dans not_found.
// @Tags         packages
// @Accept       json
// @Produce      json
// @Param        body  body      dto.CheckUpdatesRequest  true  "Packages installés (200 maximum)"
// @Success      200   {object}  dto.CheckUpdatesResponse
// @Failure      400   {object}  dto.CLIErrorResponse
// @Failure      500   {object}  dto.CLIErrorResponse
// @Router       /packages/check-updates [post]
func (h *PackageHandler) CheckUpdates(c *gin.Context) {
	var req dto.CheckUpdatesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.CLIErrorResponse{
			Code:    "INVALID_REQUEST",
			Message: "corps de requête invalide : liste packages attendue (name et version obligatoires, 200 maximum)",
		})
		return
	}

	res, err := h.pkgService.CheckUpdates(c.Request.Context(), req.Packages)
	if err != nil {
		log.Printf("ERROR [PackageHandler.CheckUpdates]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.CLIErrorResponse{
			Code:    "INTERNAL_SERVER_ERROR",
			Message: "erreur interne lors de la vérification des mises à jour",
		})
		return
	}

	c.JSON(http.StatusOK, res)
}

// UninstallTelemetry godoc
// @Summary      Signaler la désinstallation d'un package
// @Description  Enregistre un événement "uninstall" dans download_event (source cli). Route publique, aucune donnée personnelle requise.
// @Tags         packages
// @Accept       json
// @Param        name  path  string                         true  "Nom du package"
// @Param        body  body  dto.UninstallTelemetryRequest  true  "Version désinstallée"
// @Success      204
// @Failure      400   {object}  dto.CLIErrorResponse
// @Failure      404   {object}  dto.CLIErrorResponse
// @Failure      500   {object}  dto.CLIErrorResponse
// @Router       /packages/{name}/uninstall-telemetry [post]
func (h *PackageHandler) UninstallTelemetry(c *gin.Context) {
	name := c.Param("name")

	var req dto.UninstallTelemetryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.CLIErrorResponse{
			Code:    "INVALID_REQUEST",
			Message: "corps de requête invalide : le champ version est obligatoire",
		})
		return
	}

	err := h.pkgService.RecordUninstall(c.Request.Context(), name, req)
	if err != nil {
		if errors.Is(err, service.ErrPackageNotFound) {
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{
				Code:    "PACKAGE_NOT_FOUND",
				Message: "le package spécifié n'existe pas",
				Details: map[string]any{"name": name},
			})
			return
		}
		if errors.Is(err, service.ErrVersionNotFound) {
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{
				Code:    "VERSION_NOT_FOUND",
				Message: "la version demandée n'existe pas pour ce package",
				Details: map[string]any{"name": name, "version": req.Version},
			})
			return
		}

		log.Printf("ERROR [PackageHandler.UninstallTelemetry]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.CLIErrorResponse{
			Code:    "INTERNAL_SERVER_ERROR",
			Message: "erreur interne lors de l'enregistrement de la désinstallation",
		})
		return
	}

	c.Status(http.StatusNoContent)
}

// Download godoc
// @Summary      Télécharger une version d'un package
// @Description  Renvoie le lien de l'archive (commit GitHub figé), son sha256 et le manifeste, puis compte le téléchargement (download_event + downloads_count dans la même transaction). Accepte "latest". Les versions rejetées par la revue de sécurité ne sont pas téléchargeables.
// @Tags         packages
// @Produce      json
// @Param        name               path      string  true   "Nom du package"
// @Param        version            path      string  true   "Version (ou latest)"
// @Param        source             query     string  false  "Origine du téléchargement : cli (défaut) ou web"
// @Param        X-Odin-Install-Id  header    string  false  "Identifiant anonyme d'installation de la CLI"
// @Success      200                {object}  dto.DownloadResponse
// @Failure      400                {object}  dto.CLIErrorResponse
// @Failure      403                {object}  dto.CLIErrorResponse
// @Failure      404                {object}  dto.CLIErrorResponse
// @Failure      500                {object}  dto.CLIErrorResponse
// @Router       /packages/{name}/{version}/download [get]
func (h *PackageHandler) Download(c *gin.Context) {
	name := c.Param("name")
	version := c.Param("version")

	source := c.DefaultQuery("source", model.DownloadSourceCLI)
	if source != model.DownloadSourceCLI && source != model.DownloadSourceWeb {
		c.JSON(http.StatusBadRequest, dto.CLIErrorResponse{
			Code:    "INVALID_REQUEST",
			Message: "source doit valoir cli ou web",
		})
		return
	}

	var anonymousID *string
	if id := c.GetHeader("X-Odin-Install-Id"); id != "" && len(id) <= 255 {
		anonymousID = &id
	}

	res, err := h.pkgService.Download(c.Request.Context(), name, version, service.DownloadMeta{
		Source:      source,
		AnonymousID: anonymousID,
	})
	if err != nil {
		details := map[string]any{"name": name, "version": version}
		switch {
		case errors.Is(err, service.ErrPackageNotFound):
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{Code: "PACKAGE_NOT_FOUND", Message: "le package spécifié n'existe pas", Details: details})
		case errors.Is(err, service.ErrVersionNotFound):
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{Code: "VERSION_NOT_FOUND", Message: "la version demandée n'existe pas pour ce package", Details: details})
		case errors.Is(err, service.ErrArtifactUnavailable):
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{Code: "ARTIFACT_NOT_AVAILABLE", Message: "aucune archive n'est associée à cette version", Details: details})
		case errors.Is(err, service.ErrVersionRejected):
			c.JSON(http.StatusForbidden, dto.CLIErrorResponse{Code: "VERSION_REJECTED", Message: "cette version a été rejetée par la revue de sécurité", Details: details})
		default:
			log.Printf("ERROR [PackageHandler.Download]: %v", err)
			c.JSON(http.StatusInternalServerError, dto.CLIErrorResponse{Code: "INTERNAL_SERVER_ERROR", Message: "erreur interne lors du téléchargement"})
		}
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

// Publish godoc
// @Summary      Publier une nouvelle version d'un package
// @Description  Crée une version d'un agent existant, à partir d'un commit GitHub précis (les branches et tags sont refusés). Réservé au créateur de l'agent. La version est créée en pending_review et l'analyse de sécurité est demandée au service security ; si celui-ci est injoignable, la publication réussit quand même (security.status = unavailable).
// @Tags         packages
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      dto.PublishRequest  true  "Version à publier"
// @Success      201   {object}  dto.PublishResponse
// @Failure      400   {object}  dto.CLIErrorResponse
// @Failure      401   {object}  dto.ErrorResponse
// @Failure      403   {object}  dto.CLIErrorResponse
// @Failure      404   {object}  dto.CLIErrorResponse
// @Failure      409   {object}  dto.CLIErrorResponse
// @Failure      500   {object}  dto.CLIErrorResponse
// @Router       /packages/publish [post]
func (h *PackageHandler) Publish(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req dto.PublishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.CLIErrorResponse{
			Code:    "INVALID_REQUEST",
			Message: "corps de requête invalide : name, version, repo_url, commit_sha et sha256 sont obligatoires",
		})
		return
	}

	res, err := h.pkgService.Publish(c.Request.Context(), userID, bearerToken(c), req)
	if err != nil {
		var vErr *service.PublishValidationError
		switch {
		case errors.As(err, &vErr):
			c.JSON(http.StatusBadRequest, dto.CLIErrorResponse{
				Code:    "INVALID_REQUEST",
				Message: vErr.Error(),
				Details: map[string]any{"field": vErr.Field},
			})
		case errors.Is(err, service.ErrPackageNotFound):
			c.JSON(http.StatusNotFound, dto.CLIErrorResponse{
				Code:    "PACKAGE_NOT_FOUND",
				Message: "aucun agent ne porte ce nom : créez-le d'abord avec POST /catalog/agents",
				Details: map[string]any{"name": req.Name},
			})
		case errors.Is(err, service.ErrNotAgentCreator):
			c.JSON(http.StatusForbidden, dto.CLIErrorResponse{
				Code:    "NOT_AGENT_CREATOR",
				Message: "seul le créateur de l'agent peut publier une nouvelle version",
			})
		case errors.Is(err, service.ErrVersionAlreadyExists):
			c.JSON(http.StatusConflict, dto.CLIErrorResponse{
				Code:    "VERSION_ALREADY_EXISTS",
				Message: "cette version existe déjà : une version publiée ne peut pas être modifiée, publiez un nouveau numéro de version",
				Details: map[string]any{"name": req.Name, "version": req.Version},
			})
		default:
			log.Printf("ERROR [PackageHandler.Publish]: %v", err)
			c.JSON(http.StatusInternalServerError, dto.CLIErrorResponse{
				Code:    "INTERNAL_SERVER_ERROR",
				Message: "erreur interne lors de la publication",
			})
		}
		return
	}

	c.JSON(http.StatusCreated, res)
}

// bearerToken renvoie le jeton JWT brut de l'en-tête Authorization (déjà validé par RequireAuth),
// pour le transmettre aux autres services ODIN.
func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
