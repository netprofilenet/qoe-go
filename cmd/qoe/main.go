package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/netprofile/qoe-go/internal/client"
	"github.com/netprofile/qoe-go/internal/protocol"
	"github.com/netprofile/qoe-go/testplan"
	"github.com/spf13/cobra"
)

const defaultOrchestratorURL = "https://orch.netprofile.net"

// modeToEmbeddedPlan maps --mode values to embedded plan filenames.
var modeToEmbeddedPlan = map[string]string{
	"quality":     "plans/quality.json",
	"speed":       "plans/speed.json",
	"application": "plans/video-call.json",
}

func main() {
	var serverID string
	var registryURL string
	var outputFormat string
	var mode string
	var orchestratorURL string
	var planFile string

	rootCmd := &cobra.Command{
		Use:   "qoe",
		Short: "Network quality measurement tool",
	}

	testCmd := &cobra.Command{
		Use:   "test",
		Short: "Run network quality test",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPlanTest(planFile, mode, serverID, registryURL, outputFormat, orchestratorURL)
		},
	}

	testCmd.Flags().StringVar(&planFile, "plan", "", "Test plan JSON file (overrides --mode)")
	testCmd.Flags().StringVar(&mode, "mode", "", "Test mode: quality, speed, application")
	testCmd.Flags().StringVar(&serverID, "server", "", "Server ID to test against")
	testCmd.Flags().StringVar(&registryURL, "registry", "config/servers.json", "Server registry URL or file")
	testCmd.Flags().StringVar(&outputFormat, "format", "text", "Output format (text, json)")
	testCmd.Flags().StringVar(&orchestratorURL, "orchestrator", defaultOrchestratorURL, "Orchestrator URL for managed mode")

	serversCmd := &cobra.Command{
		Use:   "servers",
		Short: "List available servers",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listServers(registryURL, orchestratorURL)
		},
	}

	serversCmd.Flags().StringVar(&registryURL, "registry", "config/servers.json", "Server registry URL or file")
	serversCmd.Flags().StringVar(&orchestratorURL, "orchestrator", defaultOrchestratorURL, "Orchestrator URL")

	rootCmd.AddCommand(testCmd, serversCmd)
	rootCmd.Execute()
}

func runPlanTest(planFile, mode, serverID, registryURL, format, orchestratorURL string) error {
	var plan *testplan.TestPlan
	var err error

	if planFile != "" {
		// Custom plan from file
		plan, err = testplan.LoadFile(planFile)
		if err != nil {
			return fmt.Errorf("failed to load plan: %w", err)
		}
	} else if mode != "" {
		// Embedded plan from --mode
		plan, err = loadEmbeddedPlan(mode)
		if err != nil {
			return err
		}
	} else {
		return fmt.Errorf("--mode or --plan is required")
	}

	server, authToken, err := discoverServer(serverID, registryURL, orchestratorURL)
	if err != nil {
		return err
	}

	runner := testplan.NewRunner()
	result := runner.Run(context.Background(), plan, testplan.RunnerOptions{
		Server:    server,
		AuthToken: authToken,
	})

	if !result.Success && result.Error != nil {
		return fmt.Errorf("plan execution failed: %w", result.Error)
	}

	switch format {
	case "json":
		data, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(data))
	default:
		displayPlanResult(plan, result, server)
	}

	return nil
}

// loadEmbeddedPlan loads a plan from the embedded filesystem by mode name.
func loadEmbeddedPlan(mode string) (*testplan.TestPlan, error) {
	filename, ok := modeToEmbeddedPlan[mode]
	if !ok {
		return nil, fmt.Errorf("unknown mode %q (valid: quality, speed, application)", mode)
	}

	data, err := plansFS.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read embedded plan %q: %w", filename, err)
	}

	plan, err := testplan.ParsePlan(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse embedded plan %q: %w", filename, err)
	}

	return plan, nil
}

func discoverServer(serverID, registryURL, orchestratorURL string) (*protocol.ServerInfo, string, error) {
	var server *protocol.ServerInfo
	var err error
	var authToken string

	if orchestratorURL != "" {
		oc := client.NewOrchestratorClient(orchestratorURL)
		discovery, err := client.NewServerDiscoveryFromOrchestrator(oc)
		if err != nil {
			return nil, "", fmt.Errorf("orchestrator server discovery failed: %w", err)
		}
		if serverID != "" {
			server, err = discovery.GetServer(serverID)
		} else {
			server, err = discovery.DiscoverBest()
		}
		if err != nil {
			return nil, "", fmt.Errorf("server discovery failed: %w", err)
		}
		authToken, _, err = oc.RequestTestToken(server.ID)
		if err != nil {
			return nil, "", fmt.Errorf("failed to get test token: %w", err)
		}
	} else {
		discovery := client.NewServerDiscovery(registryURL)
		if serverID != "" {
			server, err = discovery.GetServer(serverID)
		} else {
			server, err = discovery.DiscoverBest()
		}
		if err != nil {
			return nil, "", fmt.Errorf("server discovery failed: %w", err)
		}
	}
	return server, authToken, nil
}

func listServers(registryURL string, orchestratorURL string) error {
	var servers []protocol.ServerInfo

	if orchestratorURL != "" {
		oc := client.NewOrchestratorClient(orchestratorURL)
		discovery, err := client.NewServerDiscoveryFromOrchestrator(oc)
		if err != nil {
			return fmt.Errorf("orchestrator server discovery failed: %w", err)
		}
		servers = discovery.ListServers()
	} else {
		discovery := client.NewServerDiscovery(registryURL)
		servers = discovery.ListServers()
	}

	for _, server := range servers {
		fmt.Printf("%s: %s (%s)\n", server.ID, server.Name, server.Country)
	}

	return nil
}
