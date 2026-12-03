package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"marketplace/internal/dto"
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
