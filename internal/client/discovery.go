package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/netprofile/qoe-go/internal/protocol"
)

// ServerDiscovery handles server discovery
type ServerDiscovery struct {
	registryURL string
	registry    *protocol.ServerRegistry
}

// NewServerDiscovery creates a new server discovery client
func NewServerDiscovery(registryURL string) *ServerDiscovery {
	return &ServerDiscovery{
		registryURL: registryURL,
	}
}

// LoadRegistry loads the server registry
func (sd *ServerDiscovery) LoadRegistry() error {
	if sd.registry != nil {
		return nil
	}

	var data []byte
	var err error

	// Check if it's a URL or local file
	if len(sd.registryURL) > 7 && sd.registryURL[:7] == "http://" || len(sd.registryURL) > 8 && sd.registryURL[:8] == "https://" {
		// Load from URL
		resp, err := http.Get(sd.registryURL)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		data, err = io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
	} else {
		// Load from local file
		data, err = os.ReadFile(sd.registryURL)
		if err != nil {
			return err
		}
	}

	var registry protocol.ServerRegistry
	if err := json.Unmarshal(data, &registry); err != nil {
		return err
	}

	sd.registry = &registry
	return nil
}

// DiscoverBest finds the server with lowest latency
func (sd *ServerDiscovery) DiscoverBest() (*protocol.ServerInfo, error) {
	if err := sd.LoadRegistry(); err != nil {
		return nil, err
	}

	type serverLatency struct {
		server  *protocol.ServerInfo
		latency float64
	}

	var results []serverLatency

	// Measure latency to each enabled server
	for i := range sd.registry.Servers {
		server := &sd.registry.Servers[i]
		if !server.Enabled {
			continue
		}

		latency, err := sd.measureServerLatency(server)
		if err != nil {
			continue
		}

		results = append(results, serverLatency{
			server:  server,
			latency: latency,
		})
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("no reachable servers found")
	}

	// Sort by latency
	sort.Slice(results, func(i, j int) bool {
		return results[i].latency < results[j].latency
	})

	return results[0].server, nil
}

// GetServer returns a server by ID
func (sd *ServerDiscovery) GetServer(id string) (*protocol.ServerInfo, error) {
	if err := sd.LoadRegistry(); err != nil {
		return nil, err
	}

	for i := range sd.registry.Servers {
		if sd.registry.Servers[i].ID == id {
			return &sd.registry.Servers[i], nil
		}
	}

	return nil, fmt.Errorf("server not found: %s", id)
}

// ListServers returns all servers
func (sd *ServerDiscovery) ListServers() []protocol.ServerInfo {
	if sd.registry == nil {
		sd.LoadRegistry()
	}

	if sd.registry == nil {
		return []protocol.ServerInfo{}
	}

	return sd.registry.Servers
}

// NewServerDiscoveryFromOrchestrator creates a ServerDiscovery pre-loaded with
// the server list fetched from the orchestrator API. The returned value can be
// used with DiscoverBest(), GetServer(), and ListServers() without calling
// LoadRegistry().
func NewServerDiscoveryFromOrchestrator(oc *OrchestratorClient) (*ServerDiscovery, error) {
	servers, err := oc.FetchServers()
	if err != nil {
		return nil, err
	}
	return &ServerDiscovery{
		registry: &protocol.ServerRegistry{Servers: servers},
	}, nil
}

func (sd *ServerDiscovery) measureServerLatency(server *protocol.ServerInfo) (float64, error) {
	url := fmt.Sprintf("%s/__latency", server.HTTPURL)

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	start := time.Now()
	resp, err := client.Get(url)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	latency := time.Since(start)
	return float64(latency.Microseconds()) / 1000.0, nil
}
