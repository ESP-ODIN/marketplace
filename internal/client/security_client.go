// Package client regroupe les appels HTTP vers les autres services ODIN.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrSecurityDisabled : SECURITY_API_URL n'est pas configurée, l'analyse n'a pas été demandée.
var ErrSecurityDisabled = errors.New("security service not configured")

// VersionSecuritySummary représente uniquement les champs publics extraits du service security.
type VersionSecuritySummary struct {
	Status    string  `json:"status,omitempty"`
	RiskLevel *string `json:"risk_level,omitempty"`
}

// SecurityClient communique avec le service security.
type SecurityClient interface {
	// SubmitVersion appelle POST {SECURITY_API_URL}/agents/{agentID}/versions avec le jeton
	// de l'utilisateur. L'id de la version sert de clé d'idempotence : rejouer l'appel ne
	// lance pas une deuxième analyse.
	SubmitVersion(ctx context.Context, agentID, versionID uuid.UUID, bearerToken string) error

	// GetVersionSecurity appelle GET {SECURITY_API_URL}/agents/{agentID}/versions/{versionID}/security
	// avec la clé de service interne et renvoie uniquement le statut et le niveau de risque.
	GetVersionSecurity(ctx context.Context, agentID, versionID uuid.UUID) (*VersionSecuritySummary, error)
}

type httpSecurityClient struct {
	baseURL    string
	serviceKey string
	httpClient *http.Client
}

// NewSecurityClient renvoie un client HTTP vers le service security.
// Avec une baseURL vide, chaque appel renvoie ErrSecurityDisabled (utile en dev).
func NewSecurityClient(baseURL, serviceKey string, httpClient *http.Client) SecurityClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	return &httpSecurityClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		serviceKey: strings.TrimSpace(serviceKey),
		httpClient: httpClient,
	}
}

func (c *httpSecurityClient) SubmitVersion(ctx context.Context, agentID, versionID uuid.UUID, bearerToken string) error {
	if c.baseURL == "" {
		return ErrSecurityDisabled
	}

	url := fmt.Sprintf("%s/agents/%s/versions", c.baseURL, agentID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return fmt.Errorf("securityClient.SubmitVersion: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+bearerToken)
	req.Header.Set("Idempotency-Key", versionID.String())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("securityClient.SubmitVersion: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("securityClient.SubmitVersion: statut %d : %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *httpSecurityClient) GetVersionSecurity(ctx context.Context, agentID, versionID uuid.UUID) (*VersionSecuritySummary, error) {
	if c.baseURL == "" {
		return nil, ErrSecurityDisabled
	}

	url := fmt.Sprintf("%s/agents/%s/versions/%s/security", c.baseURL, agentID, versionID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("securityClient.GetVersionSecurity: %w", err)
	}
	if c.serviceKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.serviceKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("securityClient.GetVersionSecurity: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("securityClient.GetVersionSecurity: statut %d : %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	// Tolère un payload plat ou enveloppé sous {"data": {...}} sans jamais exposer le rapport détaillé.
	var raw struct {
		Status    string  `json:"status"`
		RiskLevel *string `json:"risk_level"`
		Data      *struct {
			Status    string  `json:"status"`
			RiskLevel *string `json:"risk_level"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("securityClient.GetVersionSecurity decode: %w", err)
	}

	summary := &VersionSecuritySummary{
		Status:    raw.Status,
		RiskLevel: raw.RiskLevel,
	}
	if raw.Data != nil {
		if summary.Status == "" {
			summary.Status = raw.Data.Status
		}
		if summary.RiskLevel == nil {
			summary.RiskLevel = raw.Data.RiskLevel
		}
	}

	return summary, nil
}
