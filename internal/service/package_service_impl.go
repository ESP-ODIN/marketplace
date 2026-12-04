package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"marketplace/internal/client"
	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
)

var (
	commitSHARegexp     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sha256Regexp        = regexp.MustCompile(`^[0-9a-f]{64}$`)
	subdirSegmentRegexp = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	repoPartRegexp      = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

type packageServiceImpl struct {
	repo     repository.PackageRepository
	security client.SecurityClient
}

func NewPackageService(repo repository.PackageRepository, security client.SecurityClient) PackageService {
	return &packageServiceImpl{repo: repo, security: security}
}

func (s *packageServiceImpl) ListVersions(ctx context.Context, name string) ([]model.AgentVersion, error) {
	agentID, err := s.repo.GetAgentIDByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if agentID == nil {
		return nil, ErrPackageNotFound
	}
	return s.repo.ListVersions(ctx, *agentID)
}

func (s *packageServiceImpl) CheckUpdates(ctx context.Context, installed []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error) {
	res := &dto.CheckUpdatesResponse{
		Updates:  []dto.PackageUpdate{},
		NotFound: []string{},
	}
	if len(installed) == 0 {
		return res, nil
	}

	names := make([]string, 0, len(installed))
	seen := make(map[string]bool, len(installed))
	for _, p := range installed {
		if !seen[p.Name] {
			seen[p.Name] = true
			names = append(names, p.Name)
		}
	}

	latest, err := s.repo.GetLatestVersions(ctx, names)
	if err != nil {
		return nil, err
	}

	reported := make(map[string]bool, len(installed))
	for _, p := range installed {
		if reported[p.Name] {
			continue
		}
		reported[p.Name] = true

		v, ok := latest[p.Name]
		if !ok {
			res.NotFound = append(res.NotFound, p.Name)
			continue
		}
		if isNewerVersion(v.Version, p.Version) {
			res.Updates = append(res.Updates, dto.PackageUpdate{
				Name:           p.Name,
				CurrentVersion: p.Version,
				LatestVersion:  v.Version,
				IsStable:       v.IsStable,
				Changelog:      v.Changelog,
			})
		}
	}

	res.Count = len(res.Updates)
	return res, nil
}

func (s *packageServiceImpl) RecordUninstall(ctx context.Context, name string, req dto.UninstallTelemetryRequest) error {
	ref, err := s.repo.FindVersionRef(ctx, name, req.Version)
	if err != nil {
		return err
	}
	if ref == nil {
		return ErrPackageNotFound
	}
	if ref.VersionID == nil {
		return ErrVersionNotFound
	}

	anonymousID := trimmedOrNil(req.AnonymousID)

	return s.repo.InsertDownloadEvent(ctx, model.DownloadEvent{
		AgentID:     ref.AgentID,
		VersionID:   *ref.VersionID,
		EventType:   model.DownloadEventUninstall,
		AnonymousID: anonymousID,
		Source:      model.DownloadSourceCLI,
	})
}

func (s *packageServiceImpl) Download(ctx context.Context, name, version string, meta DownloadMeta) (*dto.DownloadResponse, error) {
	agentID, v, err := s.repo.ResolveVersion(ctx, name, version)
	if err != nil {
		return nil, err
	}
	if agentID == nil {
		return nil, ErrPackageNotFound
	}
	if v == nil {
		return nil, ErrVersionNotFound
	}
	if v.ReviewStatus == model.ReviewStatusRejected {
		return nil, ErrVersionRejected
	}
	if v.RepoLink == nil || *v.RepoLink == "" {
		return nil, ErrArtifactUnavailable
	}

	source := meta.Source
	if source == "" {
		source = model.DownloadSourceCLI
	}

	err = s.repo.RecordDownload(ctx, model.DownloadEvent{
		AgentID:     *agentID,
		VersionID:   v.ID,
		EventType:   model.DownloadEventDownload,
		AnonymousID: trimmedOrNil(meta.AnonymousID),
		Source:      source,
	})
	if err != nil {
		return nil, err
	}

	return &dto.DownloadResponse{
		Name:         name,
		Version:      v.Version,
		DownloadURL:  *v.RepoLink,
		Subdir:       v.Subdir,
		Sha256:       v.Sha256,
		SizeBytes:    v.SizeBytes,
		ReviewStatus: v.ReviewStatus,
		ManifestTOML: v.ManifestTOML,
		ManifestJSON: v.ManifestJSON,
	}, nil
}

func (s *packageServiceImpl) Publish(ctx context.Context, userID uuid.UUID, bearerToken string, req dto.PublishRequest) (*dto.PublishResponse, error) {
	archiveURL, err := validatePublishRequest(&req)
	if err != nil {
		return nil, err
	}

	agent, err := s.repo.GetAgentRefByName(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	if agent == nil {
		return nil, ErrPackageNotFound
	}
	if agent.CreatorID != userID {
		return nil, ErrNotAgentCreator
	}

	isStable := !strings.Contains(req.Version, "-") // une pré-release (1.0.0-beta) n'est pas stable
	if req.IsStable != nil {
		isStable = *req.IsStable
	}

	created, err := s.repo.InsertVersion(ctx, &model.AgentVersion{
		AgentID:      agent.ID,
		Version:      req.Version,
		Sha256:       req.Sha256,
		ManifestTOML: req.ManifestTOML,
		ManifestJSON: req.ManifestJSON,
		Changelog:    trimmedOrNil(req.Changelog),
		IsStable:     isStable,
		ReviewStatus: model.ReviewStatusPending,
		SizeBytes:    req.SizeBytes,
		RepoLink:     &archiveURL,
		Subdir:       req.Subdir,
	})
	if err != nil {
		if errors.Is(err, repository.ErrVersionAlreadyExists) {
			return nil, ErrVersionAlreadyExists
		}
		return nil, err
	}

	// La version est créée : une panne du service security ne doit pas faire échouer la
	// publication. La version reste en pending_review et l'analyse pourra être relancée.
	security := dto.PublishSecurityStatus{Status: "submitted", Message: "analyse de sécurité demandée"}
	if err := s.security.SubmitVersion(ctx, agent.ID, created.ID, bearerToken); err != nil {
		if errors.Is(err, client.ErrSecurityDisabled) {
			security = dto.PublishSecurityStatus{Status: "skipped", Message: "service security non configuré (SECURITY_API_URL)"}
		} else {
			log.Printf("WARN [PackageService.Publish] analyse de sécurité non demandée pour la version %s : %v", created.ID, err)
			security = dto.PublishSecurityStatus{Status: "unavailable", Message: "service security injoignable, la version reste en attente de revue"}
		}
	}

	return &dto.PublishResponse{Data: *created, Security: security}, nil
}

// validatePublishRequest normalise la requête (minuscules, espaces) et renvoie l'URL de
// l'archive du commit. Seuls les repos GitHub publics en https sont acceptés pour le MVP.
func validatePublishRequest(req *dto.PublishRequest) (string, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Version = strings.TrimSpace(req.Version)
	req.CommitSHA = strings.ToLower(strings.TrimSpace(req.CommitSHA))
	req.Sha256 = strings.ToLower(strings.TrimSpace(req.Sha256))

	if _, ok := parseSemver(req.Version); !ok || strings.HasPrefix(req.Version, "v") {
		return "", &PublishValidationError{Field: "version", Reason: "version semver attendue (ex : 1.2.0 ou 1.2.0-beta.1)"}
	}
	if !commitSHARegexp.MatchString(req.CommitSHA) {
		return "", &PublishValidationError{Field: "commit_sha", Reason: "SHA de commit complet attendu (40 caractères hexadécimaux) ; les branches et les tags sont refusés car modifiables"}
	}
	if !sha256Regexp.MatchString(req.Sha256) {
		return "", &PublishValidationError{Field: "sha256", Reason: "empreinte sha256 attendue (64 caractères hexadécimaux)"}
	}
	if len(req.ManifestJSON) > 0 {
		var obj map[string]any
		if err := json.Unmarshal(req.ManifestJSON, &obj); err != nil {
			return "", &PublishValidationError{Field: "manifest_json", Reason: "objet JSON attendu"}
		}
	}

	subdir, err := normalizeSubdir(req.Subdir)
	if err != nil {
		return "", err
	}
	req.Subdir = subdir

	owner, repo, ok := parseGitHubRepo(req.RepoURL)
	if !ok {
		return "", &PublishValidationError{Field: "repo_url", Reason: "URL de repo GitHub attendue (https://github.com/<owner>/<repo>)"}
	}
	return "https://github.com/" + owner + "/" + repo + "/archive/" + req.CommitSHA + ".tar.gz", nil
}

func parseGitHubRepo(raw string) (owner, repo string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.RawQuery != "" || u.Fragment != "" {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	owner, repo = parts[0], strings.TrimSuffix(parts[1], ".git")
	if !repoPartRegexp.MatchString(owner) || !repoPartRegexp.MatchString(repo) || repo == "." || repo == ".." {
		return "", "", false
	}
	return owner, repo, true
}

// normalizeSubdir valide le dossier de l'agent dans le repo : chemin relatif, segments
// simples, sans "." ni "..", pour que la CLI ne puisse pas extraire hors de l'archive.
// Vide ou "/" = racine (nil).
func normalizeSubdir(s *string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	p := strings.Trim(strings.TrimSpace(*s), "/")
	if p == "" {
		return nil, nil
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || !subdirSegmentRegexp.MatchString(seg) {
			return nil, &PublishValidationError{Field: "subdir", Reason: "chemin relatif attendu (ex : agents/doc-sync), sans \".\" ni \"..\""}
		}
	}
	return &p, nil
}

// trimmedOrNil supprime les espaces autour du texte et renvoie nil s'il est vide.
func trimmedOrNil(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
