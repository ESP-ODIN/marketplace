package service_test

import (
	"context"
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

type mockPackageRepository struct {
	getAgentIDByNameFn  func(ctx context.Context, name string) (*uuid.UUID, error)
	listVersionsFn      func(ctx context.Context, agentID uuid.UUID) ([]model.AgentVersion, error)
	getLatestVersionsFn func(ctx context.Context, names []string) (map[string]model.AgentVersion, error)
	findVersionRefFn    func(ctx context.Context, name, version string) (*repository.VersionRef, error)
	insertEventFn       func(ctx context.Context, e model.DownloadEvent) error
	getAgentRefFn       func(ctx context.Context, name string) (*repository.AgentRef, error)
	resolveVersionFn    func(ctx context.Context, name, version string) (*uuid.UUID, *model.AgentVersion, error)
	recordDownloadFn    func(ctx context.Context, e model.DownloadEvent) error
	insertVersionFn     func(ctx context.Context, v *model.AgentVersion) (*model.AgentVersion, error)
}

func (m *mockPackageRepository) GetAgentIDByName(ctx context.Context, name string) (*uuid.UUID, error) {
	return m.getAgentIDByNameFn(ctx, name)
}
func (m *mockPackageRepository) ListVersions(ctx context.Context, agentID uuid.UUID) ([]model.AgentVersion, error) {
	return m.listVersionsFn(ctx, agentID)
}
func (m *mockPackageRepository) GetLatestVersions(ctx context.Context, names []string) (map[string]model.AgentVersion, error) {
	return m.getLatestVersionsFn(ctx, names)
}
func (m *mockPackageRepository) FindVersionRef(ctx context.Context, name, version string) (*repository.VersionRef, error) {
	return m.findVersionRefFn(ctx, name, version)
}
func (m *mockPackageRepository) InsertDownloadEvent(ctx context.Context, e model.DownloadEvent) error {
	return m.insertEventFn(ctx, e)
}

func (m *mockPackageRepository) GetAgentRefByName(ctx context.Context, name string) (*repository.AgentRef, error) {
	return m.getAgentRefFn(ctx, name)
}
func (m *mockPackageRepository) ResolveVersion(ctx context.Context, name, version string) (*uuid.UUID, *model.AgentVersion, error) {
	return m.resolveVersionFn(ctx, name, version)
}
func (m *mockPackageRepository) RecordDownload(ctx context.Context, e model.DownloadEvent) error {
	return m.recordDownloadFn(ctx, e)
}
func (m *mockPackageRepository) InsertVersion(ctx context.Context, v *model.AgentVersion) (*model.AgentVersion, error) {
	return m.insertVersionFn(ctx, v)
}

// fakeSecurity enregistre les appels au service security.
type fakeSecurity struct {
	err       error
	calls     int
	agentID   uuid.UUID
	versionID uuid.UUID
	token     string
}

func (f *fakeSecurity) SubmitVersion(_ context.Context, agentID, versionID uuid.UUID, token string) error {
	f.calls++
	f.agentID, f.versionID, f.token = agentID, versionID, token
	return f.err
}

func (f *fakeSecurity) GetVersionSecurity(_ context.Context, _, _ uuid.UUID) (*client.VersionSecuritySummary, error) {
	return nil, nil
}

func newPackageService(repo repository.PackageRepository) service.PackageService {
	return service.NewPackageService(repo, &fakeSecurity{})
}

func TestPackageService_ListVersions(t *testing.T) {
	ctx := context.Background()
	agentID := uuid.New()

	t.Run("Succès - versions de l'agent", func(t *testing.T) {
		repo := &mockPackageRepository{
			getAgentIDByNameFn: func(_ context.Context, name string) (*uuid.UUID, error) {
				assert.Equal(t, "odin-crawler", name)
				return &agentID, nil
			},
			listVersionsFn: func(_ context.Context, id uuid.UUID) ([]model.AgentVersion, error) {
				assert.Equal(t, agentID, id)
				return []model.AgentVersion{{Version: "1.1.0"}, {Version: "1.0.0"}}, nil
			},
		}

		versions, err := newPackageService(repo).ListVersions(ctx, "odin-crawler")
		require.NoError(t, err)
		assert.Len(t, versions, 2)
	})

	t.Run("Erreur - package inconnu", func(t *testing.T) {
		repo := &mockPackageRepository{
			getAgentIDByNameFn: func(context.Context, string) (*uuid.UUID, error) { return nil, nil },
		}

		_, err := newPackageService(repo).ListVersions(ctx, "inconnu")
		assert.ErrorIs(t, err, service.ErrPackageNotFound)
	})
}

func TestPackageService_CheckUpdates(t *testing.T) {
	ctx := context.Background()
	changelog := "corrige le crawler"

	repo := &mockPackageRepository{
		getLatestVersionsFn: func(_ context.Context, names []string) (map[string]model.AgentVersion, error) {
			assert.ElementsMatch(t, []string{"odin-crawler", "odin-mailer", "disparu"}, names, "noms dédupliqués")
			return map[string]model.AgentVersion{
				"odin-crawler": {Version: "1.10.0", IsStable: true, Changelog: &changelog},
				"odin-mailer":  {Version: "2.0.0", IsStable: true},
			}, nil
		},
	}

	res, err := newPackageService(repo).CheckUpdates(ctx, []dto.InstalledPackage{
		{Name: "odin-crawler", Version: "1.9.0"},
		{Name: "odin-crawler", Version: "1.9.0"}, // doublon envoyé par la CLI
		{Name: "odin-mailer", Version: "2.0.0"},
		{Name: "disparu", Version: "0.1.0"},
	})
	require.NoError(t, err)

	assert.Equal(t, 1, res.Count)
	require.Len(t, res.Updates, 1)
	assert.Equal(t, dto.PackageUpdate{
		Name:           "odin-crawler",
		CurrentVersion: "1.9.0",
		LatestVersion:  "1.10.0",
		IsStable:       true,
		Changelog:      &changelog,
	}, res.Updates[0])
	assert.Equal(t, []string{"disparu"}, res.NotFound)

	t.Run("Liste vide - aucun appel BD", func(t *testing.T) {
		res, err := newPackageService(&mockPackageRepository{}).CheckUpdates(ctx, nil)
		require.NoError(t, err)
		assert.Equal(t, 0, res.Count)
		assert.NotNil(t, res.Updates)
		assert.NotNil(t, res.NotFound)
	})
}

func TestPackageService_RecordUninstall(t *testing.T) {
	ctx := context.Background()
	agentID, versionID := uuid.New(), uuid.New()

	t.Run("Succès - événement uninstall source cli", func(t *testing.T) {
		anon := "  cli-123  "
		var inserted model.DownloadEvent
		repo := &mockPackageRepository{
			findVersionRefFn: func(_ context.Context, name, version string) (*repository.VersionRef, error) {
				assert.Equal(t, "odin-crawler", name)
				assert.Equal(t, "1.0.0", version)
				return &repository.VersionRef{AgentID: agentID, VersionID: &versionID}, nil
			},
			insertEventFn: func(_ context.Context, e model.DownloadEvent) error {
				inserted = e
				return nil
			},
		}

		err := newPackageService(repo).RecordUninstall(ctx, "odin-crawler",
			dto.UninstallTelemetryRequest{Version: "1.0.0", AnonymousID: &anon})
		require.NoError(t, err)
		assert.Equal(t, agentID, inserted.AgentID)
		assert.Equal(t, versionID, inserted.VersionID)
		assert.Equal(t, model.DownloadEventUninstall, inserted.EventType)
		assert.Equal(t, model.DownloadSourceCLI, inserted.Source)
		require.NotNil(t, inserted.AnonymousID)
		assert.Equal(t, "cli-123", *inserted.AnonymousID)
		assert.Nil(t, inserted.UserID)
	})

	t.Run("Erreur - package inconnu", func(t *testing.T) {
		repo := &mockPackageRepository{
			findVersionRefFn: func(context.Context, string, string) (*repository.VersionRef, error) { return nil, nil },
		}
		err := newPackageService(repo).RecordUninstall(ctx, "x", dto.UninstallTelemetryRequest{Version: "1.0.0"})
		assert.ErrorIs(t, err, service.ErrPackageNotFound)
	})

	t.Run("Erreur - version inconnue", func(t *testing.T) {
		repo := &mockPackageRepository{
			findVersionRefFn: func(context.Context, string, string) (*repository.VersionRef, error) {
				return &repository.VersionRef{AgentID: agentID}, nil
			},
		}
		err := newPackageService(repo).RecordUninstall(ctx, "x", dto.UninstallTelemetryRequest{Version: "9.9.9"})
		assert.ErrorIs(t, err, service.ErrVersionNotFound)
	})

	t.Run("Erreur - BD propagée", func(t *testing.T) {
		dbErr := errors.New("connexion perdue")
		repo := &mockPackageRepository{
			findVersionRefFn: func(context.Context, string, string) (*repository.VersionRef, error) { return nil, dbErr },
		}
		err := newPackageService(repo).RecordUninstall(ctx, "x", dto.UninstallTelemetryRequest{Version: "1.0.0"})
		assert.ErrorIs(t, err, dbErr)
	})
}
