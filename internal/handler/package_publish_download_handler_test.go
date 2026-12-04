package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/service"
)

func TestPackageHandler_Download(t *testing.T) {
	get := func(svc service.PackageService, path string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		setupPackageCLIRouter(svc).ServeHTTP(w, req)
		return w
	}

	t.Run("200 - lien et sha256, télémétrie transmise", func(t *testing.T) {
		svc := &mockPackageService{
			downloadFn: func(_ context.Context, name, version string, meta service.DownloadMeta) (*dto.DownloadResponse, error) {
				assert.Equal(t, "odin-crawler", name)
				assert.Equal(t, "latest", version)
				assert.Equal(t, model.DownloadSourceWeb, meta.Source)
				require.NotNil(t, meta.AnonymousID)
				assert.Equal(t, "install-42", *meta.AnonymousID)
				return &dto.DownloadResponse{Name: name, Version: "1.2.0", DownloadURL: "https://github.com/x/y/archive/abc.tar.gz", Sha256: "sha"}, nil
			},
		}

		w := get(svc, "/api/v1/packages/odin-crawler/latest/download?source=web", map[string]string{"X-Odin-Install-Id": "install-42"})

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		var res dto.DownloadResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "1.2.0", res.Version)
		assert.Equal(t, "sha", res.Sha256)
	})

	t.Run("400 - source invalide", func(t *testing.T) {
		w := get(&mockPackageService{}, "/api/v1/packages/x/1.0.0/download?source=ftp", nil)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{service.ErrPackageNotFound, http.StatusNotFound, "PACKAGE_NOT_FOUND"},
		{service.ErrVersionNotFound, http.StatusNotFound, "VERSION_NOT_FOUND"},
		{service.ErrArtifactUnavailable, http.StatusNotFound, "ARTIFACT_NOT_AVAILABLE"},
		{service.ErrVersionRejected, http.StatusForbidden, "VERSION_REJECTED"},
		{errors.New("db down"), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			svc := &mockPackageService{
				downloadFn: func(context.Context, string, string, service.DownloadMeta) (*dto.DownloadResponse, error) {
					return nil, tc.err
				},
			}
			w := get(svc, "/api/v1/packages/x/1.0.0/download", nil)

			assert.Equal(t, tc.status, w.Code)
			var res dto.CLIErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
			assert.Equal(t, tc.code, res.Code)
		})
	}
}

func TestPackageHandler_Publish(t *testing.T) {
	userID := uuid.New()
	body := `{"name":"odin-crawler","version":"1.2.0","repo_url":"https://github.com/odin/odin-crawler",` +
		`"commit_sha":"3f5c78e0b1d2a4c6e8f0a1b3c5d7e9f1a2b4c6d8",` +
		`"sha256":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"}`

	t.Run("401 - sans jeton", func(t *testing.T) {
		r, _ := setupPackageCLIRouterWithAuth(t, &mockPackageService{})
		w := doJSON(r, http.MethodPost, "/api/v1/packages/publish", body, "")
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("201 - utilisateur et jeton transmis au service", func(t *testing.T) {
		var token string
		r, sign := setupPackageCLIRouterWithAuth(t, &mockPackageService{
			publishFn: func(_ context.Context, uID uuid.UUID, tok string, req dto.PublishRequest) (*dto.PublishResponse, error) {
				assert.Equal(t, userID, uID)
				assert.Equal(t, token, tok)
				assert.Equal(t, "odin-crawler", req.Name)
				return &dto.PublishResponse{
					Data:     model.AgentVersion{Version: req.Version, ReviewStatus: model.ReviewStatusPending},
					Security: dto.PublishSecurityStatus{Status: "submitted"},
				}, nil
			},
		})
		token = sign(userID)

		w := doJSON(r, http.MethodPost, "/api/v1/packages/publish", body, token)

		assert.Equal(t, http.StatusCreated, w.Code)
		var res dto.PublishResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "submitted", res.Security.Status)
		assert.Equal(t, model.ReviewStatusPending, res.Data.ReviewStatus)
	})

	t.Run("400 - champ obligatoire manquant", func(t *testing.T) {
		r, sign := setupPackageCLIRouterWithAuth(t, &mockPackageService{})
		w := doJSON(r, http.MethodPost, "/api/v1/packages/publish", `{"name":"odin-crawler"}`, sign(userID))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"validation", &service.PublishValidationError{Field: "commit_sha", Reason: "SHA attendu"}, http.StatusBadRequest, "INVALID_REQUEST"},
		{"agent inconnu", service.ErrPackageNotFound, http.StatusNotFound, "PACKAGE_NOT_FOUND"},
		{"pas le créateur", service.ErrNotAgentCreator, http.StatusForbidden, "NOT_AGENT_CREATOR"},
		{"version existante", service.ErrVersionAlreadyExists, http.StatusConflict, "VERSION_ALREADY_EXISTS"},
		{"erreur interne", errors.New("db down"), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, sign := setupPackageCLIRouterWithAuth(t, &mockPackageService{
				publishFn: func(context.Context, uuid.UUID, string, dto.PublishRequest) (*dto.PublishResponse, error) {
					return nil, tc.err
				},
			})
			w := doJSON(r, http.MethodPost, "/api/v1/packages/publish", body, sign(userID))

			assert.Equal(t, tc.status, w.Code)
			var res dto.CLIErrorResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
			assert.Equal(t, tc.code, res.Code)
		})
	}

	t.Run("validation - champ indiqué dans details", func(t *testing.T) {
		r, sign := setupPackageCLIRouterWithAuth(t, &mockPackageService{
			publishFn: func(context.Context, uuid.UUID, string, dto.PublishRequest) (*dto.PublishResponse, error) {
				return nil, &service.PublishValidationError{Field: "commit_sha", Reason: "SHA attendu"}
			},
		})
		w := doJSON(r, http.MethodPost, "/api/v1/packages/publish", body, sign(userID))

		var res dto.CLIErrorResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "commit_sha", res.Details["field"])
	})
}
