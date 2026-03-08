package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/netprofile/qoe-go/internal/protocol"
)

// OrchestratorClient communicates with the orchestrator API for server
// discovery, test-token issuance, and result submission.
type OrchestratorClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewOrchestratorClient creates a new client for the given orchestrator base URL.
// Trailing slashes are stripped from the URL.
func NewOrchestratorClient(baseURL string) *OrchestratorClient {
	return &OrchestratorClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// ---------- response structs (camelCase JSON from the orchestrator) ----------

// orchestratorServerInfo mirrors protocol.ServerInfo but uses the camelCase
// JSON keys that the orchestrator API returns.
type orchestratorServerInfo struct {
	ID                 string                    `json:"id"`
	Name               string                    `json:"name"`
	Country            string                    `json:"country"`
	HTTPURL            string                    `json:"httpUrl"`
	WebRTCSignalingURL string                    `json:"webrtcSignalingUrl"`
	STUNServers        []string                  `json:"stunServers"`
	TURNServers        []orchestratorTURNServer  `json:"turnServers"`
	Enabled            bool                      `json:"enabled"`
}

type orchestratorTURNServer struct {
	URLs       string `json:"urls"`
	Username   string `json:"username,omitempty"`
	Credential string `json:"credential,omitempty"`
}

type serversResponse struct {
	Servers []orchestratorServerInfo `json:"servers"`
}

type testTokenRequest struct {
	ServerID string `json:"serverId"`
}

type testTokenResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
	ServerID  string `json:"serverId"`
	TestID    string `json:"testId"`
}

// ---------- public methods ---------------------------------------------------

// FetchServers calls GET /api/servers and returns the list of available servers.
func (oc *OrchestratorClient) FetchServers() ([]protocol.ServerInfo, error) {
	url := oc.baseURL + "/api/servers"

	resp, err := oc.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: fetch servers: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("orchestrator: fetch servers: status %d: %s", resp.StatusCode, string(body))
	}

	var sResp serversResponse
	if err := json.NewDecoder(resp.Body).Decode(&sResp); err != nil {
		return nil, fmt.Errorf("orchestrator: fetch servers: decode: %w", err)
	}

	servers := make([]protocol.ServerInfo, len(sResp.Servers))
	for i, s := range sResp.Servers {
		turns := make([]protocol.TURNServer, len(s.TURNServers))
		for j, t := range s.TURNServers {
			turns[j] = protocol.TURNServer{
				URLs:       t.URLs,
				Username:   t.Username,
				Credential: t.Credential,
			}
		}
		servers[i] = protocol.ServerInfo{
			ID:                 s.ID,
			Name:               s.Name,
			Country:            s.Country,
			HTTPURL:            s.HTTPURL,
			WebRTCSignalingURL: s.WebRTCSignalingURL,
			STUNServers:        s.STUNServers,
			TURNServers:        turns,
			Enabled:            s.Enabled,
		}
	}

	return servers, nil
}

// RequestTestToken asks the orchestrator for a short-lived test token for the
// given server. It returns the token and the test ID assigned by the
// orchestrator.
func (oc *OrchestratorClient) RequestTestToken(serverID string) (token string, testID string, err error) {
	url := oc.baseURL + "/api/test-token"

	payload, err := json.Marshal(testTokenRequest{ServerID: serverID})
	if err != nil {
		return "", "", fmt.Errorf("orchestrator: request token: marshal: %w", err)
	}

	resp, err := oc.httpClient.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", "", fmt.Errorf("orchestrator: request token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return "", "", fmt.Errorf("orchestrator: request token: status %d: %s", resp.StatusCode, string(body))
	}

	var tResp testTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tResp); err != nil {
		return "", "", fmt.Errorf("orchestrator: request token: decode: %w", err)
	}

	return tResp.Token, tResp.TestID, nil
}

// SubmitResults posts test results to POST /api/results with the supplied
// Bearer token. The results value is marshaled to JSON as-is.
func (oc *OrchestratorClient) SubmitResults(token string, results interface{}) error {
	url := oc.baseURL + "/api/results"

	payload, err := json.Marshal(results)
	if err != nil {
		return fmt.Errorf("orchestrator: submit results: marshal: %w", err)
	}

	resp, err := doPost(oc.httpClient, url, bytes.NewReader(payload), "application/json", token)
	if err != nil {
		return fmt.Errorf("orchestrator: submit results: %w", err)
	}
	defer resp.Body.Close()

	// Drain body so the connection can be reused.
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("orchestrator: submit results: unexpected status %d", resp.StatusCode)
	}

	return nil
}
