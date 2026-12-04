package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/client"
	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
	"marketplace/internal/service"
)

const (
	validCommit = "3f5c78e0b1d2a4c6e8f0a1b3c5d7e9f1a2b4c6d8"
	validSha256 = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

func strPtr(s string) *string { return &s }

func TestPackageService_Download(t *testing.T) {
	ctx := context.Background()
	agentID, versionID := uuid.New(), uuid.New()
	link := "https://github.com/odin/odin-crawler/archive/" + validCommit + ".tar.gz"

	version := func(status string, repoLink *string) *model.AgentVersion {
		return &model.AgentVersion{
			ID: versionID, AgentID: agentID, Version: "1.2.0", Sha256: validSha256,
			ReviewStatus: status, RepoLink: repoLink, ManifestJSON: json.RawMessage(`{"a":1}`),
		}
	}

	t.Run("Succès - lien, sha256 et événement download", func(t *testing.T) {
		var recorded model.DownloadEvent
		repo := &mockPackageRepository{
			resolveVersionFn: func(_ context.Context, name, v string) (*uuid.UUID, *model.AgentVersion, error) {
				assert.Equal(t, "odin-crawler", name)
				assert.Equal(t, "latest", v)
				return &agentID, version(model.ReviewStatusPublished, &link), nil
			},
			recordDownloadFn: func(_ context.Context, e model.DownloadEvent) error {
				recorded = e
				return nil
			},
		}

		res, err := newPackageService(repo).Download(ctx, "odin-crawler", "latest",
			service.DownloadMeta{Source: model.DownloadSourceWeb, AnonymousID: strPtr(" install-1 ")})
		require.NoError(t, err)

		assert.Equal(t, "1.2.0", res.Version, "latest résolu vers la vraie version")
		assert.Equal(t, link, res.DownloadURL)
		assert.Equal(t, validSha256, res.Sha256)
		assert.JSONEq(t, `{"a":1}`, string(res.ManifestJSON))
		assert.Nil(t, res.Subdir, "agent à la racine du repo")

		assert.Equal(t, agentID, recorded.AgentID)
		assert.Equal(t, versionID, recorded.VersionID)
		assert.Equal(t, model.DownloadEventDownload, recorded.EventType)
		assert.Equal(t, model.DownloadSourceWeb, recorded.Source)
		assert.Equal(t, "install-1", *recorded.AnonymousID)
	})

	t.Run("Subdir transmis à la CLI", func(t *testing.T) {
		repo := &mockPackageRepository{
			resolveVersionFn: func(context.Context, string, string) (*uuid.UUID, *model.AgentVersion, error) {
				v := version(model.ReviewStatusPending, &link)
				v.Subdir = strPtr("agents/doc-sync")
				return &agentID, v, nil
			},
			recordDownloadFn: func(context.Context, model.DownloadEvent) error { return nil },
		}
		res, err := newPackageService(repo).Download(ctx, "odin-crawler", "1.2.0", service.DownloadMeta{})
		require.NoError(t, err)
		require.NotNil(t, res.Subdir)
		assert.Equal(t, "agents/doc-sync", *res.Subdir)
	})

	t.Run("Source cli par défaut", func(t *testing.T) {
		repo := &mockPackageRepository{
			resolveVersionFn: func(context.Context, string, string) (*uuid.UUID, *model.AgentVersion, error) {
				return &agentID, version(model.ReviewStatusPending, &link), nil
			},
			recordDownloadFn: func(_ context.Context, e model.DownloadEvent) error {
				assert.Equal(t, model.DownloadSourceCLI, e.Source)
				assert.Nil(t, e.AnonymousID)
				return nil
			},
		}
		_, err := newPackageService(repo).Download(ctx, "x", "1.2.0", service.DownloadMeta{})
		require.NoError(t, err)
	})

	cases := []struct {
		name    string
		agent   *uuid.UUID
		version *model.AgentVersion
		want    error
	}{
		{"package inconnu", nil, nil, service.ErrPackageNotFound},
		{"version inconnue", &agentID, nil, service.ErrVersionNotFound},
		{"version rejetée", &agentID, version(model.ReviewStatusRejected, &link), service.ErrVersionRejected},
		{"aucune archive", &agentID, version(model.ReviewStatusPublished, nil), service.ErrArtifactUnavailable},
	}
	for _, tc := range cases {
		t.Run("Erreur - "+tc.name+" (aucun téléchargement compté)", func(t *testing.T) {
			repo := &mockPackageRepository{
				resolveVersionFn: func(context.Context, string, string) (*uuid.UUID, *model.AgentVersion, error) {
					return tc.agent, tc.version, nil
				},
				recordDownloadFn: func(context.Context, model.DownloadEvent) error {
					t.Fatal("le téléchargement ne doit pas être compté")
					return nil
				},
			}
			_, err := newPackageService(repo).Download(ctx, "x", "1.2.0", service.DownloadMeta{})
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func validPublishRequest() dto.PublishRequest {
	return dto.PublishRequest{
		Name:      "odin-crawler",
		Version:   "1.2.0",
		RepoURL:   "https://github.com/odin/odin-crawler.git",
		CommitSHA: "  " + "3F5C78E0B1D2A4C6E8F0A1B3C5D7E9F1A2B4C6D8" + " ",
		Sha256:    validSha256,
	}
}

func TestPackageService_Publish(t *testing.T) {
	ctx := context.Background()
	agentID, creatorID, newVersionID := uuid.New(), uuid.New(), uuid.New()

	ownedAgent := func(context.Context, string) (*repository.AgentRef, error) {
		return &repository.AgentRef{ID: agentID, CreatorID: creatorID}, nil
	}
	echoInsert := func(_ context.Context, v *model.AgentVersion) (*model.AgentVersion, error) {
		created := *v
		created.ID = newVersionID
		return &created, nil
	}

	t.Run("Succès - version créée en pending_review, lien vers le commit, security appelé", func(t *testing.T) {
		var inserted model.AgentVersion
		repo := &mockPackageRepository{
			getAgentRefFn: ownedAgent,
			insertVersionFn: func(ctx context.Context, v *model.AgentVersion) (*model.AgentVersion, error) {
				inserted = *v
				return echoInsert(ctx, v)
			},
		}
		sec := &fakeSecurity{}

		res, err := service.NewPackageService(repo, sec).Publish(ctx, creatorID, "user-token", validPublishRequest())
		require.NoError(t, err)

		assert.Equal(t, agentID, inserted.AgentID)
		assert.Equal(t, model.ReviewStatusPending, inserted.ReviewStatus)
		assert.True(t, inserted.IsStable, "sans pré-release, la version est stable")
		require.NotNil(t, inserted.RepoLink)
		assert.Equal(t, "https://github.com/odin/odin-crawler/archive/"+validCommit+".tar.gz", *inserted.RepoLink,
			"lien figé sur le commit, SHA en minuscules, .git retiré")

		assert.Equal(t, 1, sec.calls)
		assert.Equal(t, agentID, sec.agentID)
		assert.Equal(t, newVersionID, sec.versionID, "l'id de version sert de clé d'idempotence")
		assert.Equal(t, "user-token", sec.token)
		assert.Equal(t, "submitted", res.Security.Status)
	})

	t.Run("Subdir normalisé et enregistré, absent = racine", func(t *testing.T) {
		cases := []struct {
			in   *string
			want *string
		}{
			{strPtr(" /agents/doc-sync/ "), strPtr("agents/doc-sync")},
			{strPtr("/"), nil},
			{nil, nil},
		}
		for _, c := range cases {
			var inserted model.AgentVersion
			repo := &mockPackageRepository{
				getAgentRefFn: ownedAgent,
				insertVersionFn: func(ctx context.Context, v *model.AgentVersion) (*model.AgentVersion, error) {
					inserted = *v
					return echoInsert(ctx, v)
				},
			}
			req := validPublishRequest()
			req.Subdir = c.in
			_, err := newPackageService(repo).Publish(ctx, creatorID, "tok", req)
			require.NoError(t, err)
			assert.Equal(t, c.want, inserted.Subdir)
		}
	})

	t.Run("Pré-release non stable par défaut", func(t *testing.T) {
		repo := &mockPackageRepository{
			getAgentRefFn: ownedAgent,
			insertVersionFn: func(ctx context.Context, v *model.AgentVersion) (*model.AgentVersion, error) {
				assert.False(t, v.IsStable)
				return echoInsert(ctx, v)
			},
		}
		req := validPublishRequest()
		req.Version = "2.0.0-beta.1"
		_, err := newPackageService(repo).Publish(ctx, creatorID, "tok", req)
		require.NoError(t, err)
	})

	t.Run("Security injoignable - la publication réussit quand même", func(t *testing.T) {
		repo := &mockPackageRepository{getAgentRefFn: ownedAgent, insertVersionFn: echoInsert}
		res, err := service.NewPackageService(repo, &fakeSecurity{err: errors.New("connection refused")}).
			Publish(ctx, creatorID, "tok", validPublishRequest())
		require.NoError(t, err)
		assert.Equal(t, "unavailable", res.Security.Status)
		assert.Equal(t, model.ReviewStatusPending, res.Data.ReviewStatus)
	})

	t.Run("Security non configuré - skipped", func(t *testing.T) {
		repo := &mockPackageRepository{getAgentRefFn: ownedAgent, insertVersionFn: echoInsert}
		res, err := service.NewPackageService(repo, &fakeSecurity{err: client.ErrSecurityDisabled}).
			Publish(ctx, creatorID, "tok", validPublishRequest())
		require.NoError(t, err)
		assert.Equal(t, "skipped", res.Security.Status)
	})

	t.Run("Erreur - 403 si l'utilisateur n'est pas le créateur", func(t *testing.T) {
		repo := &mockPackageRepository{
			getAgentRefFn: ownedAgent,
			insertVersionFn: func(context.Context, *model.AgentVersion) (*model.AgentVersion, error) {
				t.Fatal("aucune version ne doit être créée")
				return nil, nil
			},
		}
		_, err := newPackageService(repo).Publish(ctx, uuid.New(), "tok", validPublishRequest())
		assert.ErrorIs(t, err, service.ErrNotAgentCreator)
	})

	t.Run("Erreur - agent inconnu", func(t *testing.T) {
		repo := &mockPackageRepository{
			getAgentRefFn: func(context.Context, string) (*repository.AgentRef, error) { return nil, nil },
		}
		_, err := newPackageService(repo).Publish(ctx, creatorID, "tok", validPublishRequest())
		assert.ErrorIs(t, err, service.ErrPackageNotFound)
	})

	t.Run("Erreur - version déjà publiée, security non appelé", func(t *testing.T) {
		sec := &fakeSecurity{}
		repo := &mockPackageRepository{
			getAgentRefFn: ownedAgent,
			insertVersionFn: func(context.Context, *model.AgentVersion) (*model.AgentVersion, error) {
				return nil, repository.ErrVersionAlreadyExists
			},
		}
		_, err := service.NewPackageService(repo, sec).Publish(ctx, creatorID, "tok", validPublishRequest())
		assert.ErrorIs(t, err, service.ErrVersionAlreadyExists)
		assert.Equal(t, 0, sec.calls)
	})

	invalid := []struct {
		name  string
		field string
		edit  func(r *dto.PublishRequest)
	}{
		{"branche au lieu d'un commit", "commit_sha", func(r *dto.PublishRequest) { r.CommitSHA = "main" }},
		{"tag au lieu d'un commit", "commit_sha", func(r *dto.PublishRequest) { r.CommitSHA = "v1.2.0" }},
		{"SHA court", "commit_sha", func(r *dto.PublishRequest) { r.CommitSHA = "3f5c78e" }},
		{"sha256 invalide", "sha256", func(r *dto.PublishRequest) { r.Sha256 = "abc" }},
		{"version non semver", "version", func(r *dto.PublishRequest) { r.Version = "1.2" }},
		{"version préfixée par v", "version", func(r *dto.PublishRequest) { r.Version = "v1.2.0" }},
		{"repo hors GitHub", "repo_url", func(r *dto.PublishRequest) { r.RepoURL = "https://gitlab.com/odin/odin-crawler" }},
		{"repo en http", "repo_url", func(r *dto.PublishRequest) { r.RepoURL = "http://github.com/odin/odin-crawler" }},
		{"URL d'une branche", "repo_url", func(r *dto.PublishRequest) { r.RepoURL = "https://github.com/odin/odin-crawler/tree/main" }},
		{"manifest_json pas un objet", "manifest_json", func(r *dto.PublishRequest) { r.ManifestJSON = json.RawMessage(`[1,2]`) }},
		{"subdir qui remonte", "subdir", func(r *dto.PublishRequest) { r.Subdir = strPtr("agents/../../etc") }},
		{"subdir avec segment vide", "subdir", func(r *dto.PublishRequest) { r.Subdir = strPtr("agents//doc-sync") }},
		{"subdir avec caractère interdit", "subdir", func(r *dto.PublishRequest) { r.Subdir = strPtr("agents/doc sync") }},
	}
	for _, tc := range invalid {
		t.Run("Validation - "+tc.name, func(t *testing.T) {
			req := validPublishRequest()
			tc.edit(&req)

			_, err := newPackageService(&mockPackageRepository{}).Publish(ctx, creatorID, "tok", req)

			var vErr *service.PublishValidationError
			require.ErrorAs(t, err, &vErr)
			assert.Equal(t, tc.field, vErr.Field)
		})
	}
}
