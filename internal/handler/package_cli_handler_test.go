package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/handler"
	"marketplace/internal/middleware"
	"marketplace/internal/model"
	"marketplace/internal/service"
)

type mockPackageService struct {
	listVersionsFn    func(ctx context.Context, name string) ([]model.AgentVersion, error)
	checkUpdatesFn    func(ctx context.Context, installed []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error)
	recordUninstallFn func(ctx context.Context, name string, req dto.UninstallTelemetryRequest) error
	downloadFn        func(ctx context.Context, name, version string, meta service.DownloadMeta) (*dto.DownloadResponse, error)
	publishFn         func(ctx context.Context, userID uuid.UUID, token string, req dto.PublishRequest) (*dto.PublishResponse, error)
}

func (m *mockPackageService) Download(ctx context.Context, name, version string, meta service.DownloadMeta) (*dto.DownloadResponse, error) {
	return m.downloadFn(ctx, name, version, meta)
}
func (m *mockPackageService) Publish(ctx context.Context, userID uuid.UUID, token string, req dto.PublishRequest) (*dto.PublishResponse, error) {
	return m.publishFn(ctx, userID, token, req)
}

func (m *mockPackageService) ListVersions(ctx context.Context, name string) ([]model.AgentVersion, error) {
	return m.listVersionsFn(ctx, name)
}
func (m *mockPackageService) CheckUpdates(ctx context.Context, installed []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error) {
	return m.checkUpdatesFn(ctx, installed)
}
func (m *mockPackageService) RecordUninstall(ctx context.Context, name string, req dto.UninstallTelemetryRequest) error {
	return m.recordUninstallFn(ctx, name, req)
}

// setupPackageCLIRouter reprend l'ordre des routes de router/package_routes.go
// pour vérifier aussi qu'elles ne se masquent pas entre elles.
func setupPackageCLIRouter(pkg service.PackageService) *gin.Engine {
	r, _ := setupPackageCLIRouterWithAuth(nil, pkg)
	return r
}

func setupPackageCLIRouterWithAuth(t *testing.T, pkg service.PackageService) (*gin.Engine, func(uuid.UUID) string) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := handler.NewPackageHandler(&mockAgentService{}, pkg)

	var authMiddleware gin.HandlerFunc = func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) }
	var sign func(uuid.UUID) string
	if t != nil {
		authenticator, s := newTestAuth(t)
		authMiddleware, sign = middleware.RequireAuth(authenticator), s
	}

	packages := r.Group("/api/v1/packages")
	{
		packages.GET("/search", h.Search)
		packages.POST("/check-updates", h.CheckUpdates)
		packages.POST("/publish", authMiddleware, h.Publish)
		packages.GET("/:name/versions", h.ListVersions)
		packages.GET("/:name/:version", h.GetByNameAndVersion)
		packages.GET("/:name/:version/download", h.Download)
		packages.POST("/:name/uninstall-telemetry", h.UninstallTelemetry)
	}
	return r, sign
}

func TestPackageHandler_ListVersions(t *testing.T) {
	t.Run("200 - liste des versions", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{
			listVersionsFn: func(_ context.Context, name string) ([]model.AgentVersion, error) {
				assert.Equal(t, "odin-crawler", name)
				return []model.AgentVersion{
					{Version: "1.1.0", ReviewStatus: model.ReviewStatusPublished, ManifestJSON: json.RawMessage(`{"permissions":["net"]}`)},
					{Version: "1.0.0", ReviewStatus: model.ReviewStatusPending},
				}, nil
			},
		})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/packages/odin-crawler/versions", nil))

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.PackageVersionsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "odin-crawler", res.Name)
		assert.Equal(t, 2, res.Count)
		assert.Equal(t, "1.1.0", res.Data[0].Version)
		assert.JSONEq(t, `{"permissions":["net"]}`, string(res.Data[0].ManifestJSON), "manifest_json renvoyé comme objet JSON")
	})

	t.Run("404 - PACKAGE_NOT_FOUND", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{
			listVersionsFn: func(context.Context, string) ([]model.AgentVersion, error) {
				return nil, service.ErrPackageNotFound
			},
		})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/packages/inconnu/versions", nil))

		assert.Equal(t, http.StatusNotFound, w.Code)
		var res dto.CLIErrorResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "PACKAGE_NOT_FOUND", res.Code)
	})

	t.Run("500 - erreur interne", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{
			listVersionsFn: func(context.Context, string) ([]model.AgentVersion, error) {
				return nil, errors.New("db down")
			},
		})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/packages/x/versions", nil))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestPackageHandler_CheckUpdates(t *testing.T) {
	t.Run("200 - mises à jour renvoyées", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{
			checkUpdatesFn: func(_ context.Context, installed []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error) {
				require.Len(t, installed, 1)
				assert.Equal(t, dto.InstalledPackage{Name: "odin-crawler", Version: "1.0.0"}, installed[0])
				return &dto.CheckUpdatesResponse{
					Count:    1,
					Updates:  []dto.PackageUpdate{{Name: "odin-crawler", CurrentVersion: "1.0.0", LatestVersion: "1.1.0"}},
					NotFound: []string{},
				}, nil
			},
		})

		body := `{"packages":[{"name":"odin-crawler","version":"1.0.0"}]}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/packages/check-updates", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.CheckUpdatesResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "1.1.0", res.Updates[0].LatestVersion)
	})

	for name, body := range map[string]string{
		"400 - corps absent":      ``,
		"400 - packages manquant": `{}`,
		"400 - version manquante": `{"packages":[{"name":"odin-crawler"}]}`,
		"400 - JSON mal formé":    `{"packages":`,
		"400 - nom vide":          `{"packages":[{"name":"","version":"1.0.0"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := setupPackageCLIRouter(&mockPackageService{
				checkUpdatesFn: func(context.Context, []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error) {
					t.Fatal("le service ne doit pas être appelé")
					return nil, nil
				},
			})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/packages/check-updates", bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code)
			var res dto.CLIErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
			assert.Equal(t, "INVALID_REQUEST", res.Code)
		})
	}
}

func TestPackageHandler_UninstallTelemetry(t *testing.T) {
	post := func(r *gin.Engine, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	t.Run("204 - événement enregistré", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{
			recordUninstallFn: func(_ context.Context, name string, req dto.UninstallTelemetryRequest) error {
				assert.Equal(t, "odin-crawler", name)
				assert.Equal(t, "1.0.0", req.Version)
				require.NotNil(t, req.AnonymousID)
				assert.Equal(t, "cli-123", *req.AnonymousID)
				return nil
			},
		})

		w := post(r, "/api/v1/packages/odin-crawler/uninstall-telemetry", `{"version":"1.0.0","anonymous_id":"cli-123"}`)
		assert.Equal(t, http.StatusNoContent, w.Code)
		assert.Empty(t, w.Body.String())
	})

	t.Run("400 - version manquante", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{})
		w := post(r, "/api/v1/packages/odin-crawler/uninstall-telemetry", `{}`)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("404 - VERSION_NOT_FOUND", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{
			recordUninstallFn: func(context.Context, string, dto.UninstallTelemetryRequest) error {
				return service.ErrVersionNotFound
			},
		})
		w := post(r, "/api/v1/packages/odin-crawler/uninstall-telemetry", `{"version":"9.9.9"}`)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var res dto.CLIErrorResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "VERSION_NOT_FOUND", res.Code)
		assert.Equal(t, "9.9.9", res.Details["version"])
	})

	t.Run("404 - PACKAGE_NOT_FOUND", func(t *testing.T) {
		r := setupPackageCLIRouter(&mockPackageService{
			recordUninstallFn: func(context.Context, string, dto.UninstallTelemetryRequest) error {
				return service.ErrPackageNotFound
			},
		})
		w := post(r, "/api/v1/packages/inconnu/uninstall-telemetry", `{"version":"1.0.0"}`)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

func TestPackageRoutes_PasDeConflit(t *testing.T) {
	// GET /packages/{name}/{version} doit toujours fonctionner à côté de /packages/{name}/versions.
	called := false
	r := gin.New()
	h := handler.NewPackageHandler(&mockAgentService{
		getPackageVersionFn: func(_ context.Context, name, version string) (*model.Agent, *model.AgentVersion, error) {
			called = true
			assert.Equal(t, "odin-crawler", name)
			assert.Equal(t, "1.0.0", version)
			return &model.Agent{Name: name}, &model.AgentVersion{Version: version}, nil
		},
	}, &mockPackageService{})
	r.GET("/packages/:name/versions", h.ListVersions)
	r.GET("/packages/:name/:version", h.GetByNameAndVersion)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/packages/odin-crawler/1.0.0", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, called)
}
