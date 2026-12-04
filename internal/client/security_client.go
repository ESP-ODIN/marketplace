// Package client regroupe les appels HTTP vers les autres services ODIN.
package client

import (
	"context"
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

// SecurityClient soumet une nouvelle version au pipeline du service security.
type SecurityClient interface {
	// SubmitVersion appelle POST {SECURITY_API_URL}/agents/{agentID}/versions avec le jeton
	// de l'utilisateur. L'id de la version sert de clé d'idempotence : rejouer l'appel ne
	// lance pas une deuxième analyse.
	SubmitVersion(ctx context.Context, agentID, versionID uuid.UUID, bearerToken string) error
}

type httpSecurityClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewSecurityClient renvoie un client HTTP vers le service security.
// Avec une baseURL vide, chaque appel renvoie ErrSecurityDisabled (utile en dev).
func NewSecurityClient(baseURL string, httpClient *http.Client) SecurityClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	return &httpSecurityClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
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
