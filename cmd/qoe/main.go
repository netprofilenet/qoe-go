package main

import (
	"fmt"
	"strings"

	"github.com/netprofile/qoe-go/internal/client"
	"github.com/netprofile/qoe-go/internal/protocol"
	"github.com/spf13/cobra"
)

func main() {
	var serverID string
	var registryURL string
	var outputFormat string
	var skipTests []string
	var mode string
	var apps string
	var orchestratorURL string

	rootCmd := &cobra.Command{
		Use:   "qoe",
		Short: "Network quality measurement tool",
	}

	testCmd := &cobra.Command{
		Use:   "test",
		Short: "Run network quality test",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTest(serverID, registryURL, outputFormat, skipTests, mode, apps, orchestratorURL)
		},
	}

	testCmd.Flags().StringVar(&mode, "mode", "", "Test mode: quality, speed, application (REQUIRED)")
	testCmd.Flags().StringVar(&apps, "apps", "", "Application tests (for --mode=application): streaming, gaming, conference (comma-separated)")
	testCmd.Flags().StringVar(&serverID, "server", "", "Server ID to test against")
	testCmd.Flags().StringVar(&registryURL, "registry", "config/servers.json", "Server registry URL or file")
	testCmd.Flags().StringVar(&outputFormat, "format", "text", "Output format (text, json, csv)")
	testCmd.Flags().StringSliceVar(&skipTests, "skip", []string{}, "Tests to skip (download,upload,latency,packet-loss)")
	testCmd.Flags().StringVar(&orchestratorURL, "orchestrator", "", "Orchestrator URL for managed mode")
	testCmd.MarkFlagRequired("mode")

	serversCmd := &cobra.Command{
		Use:   "servers",
		Short: "List available servers",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listServers(registryURL, orchestratorURL)
		},
	}

	serversCmd.Flags().StringVar(&registryURL, "registry", "config/servers.json", "Server registry URL or file")
	serversCmd.Flags().StringVar(&orchestratorURL, "orchestrator", "", "Orchestrator URL")

	rootCmd.AddCommand(testCmd, serversCmd)
	rootCmd.Execute()
}

func runTest(serverID, registryURL, format string, skipTests []string, mode string, apps string, orchestratorURL string) error {
	// Validate mode
	testMode := protocol.TestMode(mode)
	if err := testMode.Validate(); err != nil {
		return err
	}

	// Parse and validate application tests if in application mode
	var appTests []protocol.AppTest
	if testMode == protocol.ModeApplication {
		if apps == "" {
			return fmt.Errorf("--apps is required for application mode (streaming, gaming, conference)")
		}

		// Parse comma-separated app tests
		appStrings := strings.Split(apps, ",")
		for _, appStr := range appStrings {
			appTest := protocol.AppTest(strings.TrimSpace(appStr))
			if err := appTest.Validate(); err != nil {
				return err
			}
			appTests = append(appTests, appTest)
		}
	}

	var server *protocol.ServerInfo
	var err error
	var oc *client.OrchestratorClient
	var authToken string
	var testID string

	if orchestratorURL != "" {
		// Orchestrated mode: use orchestrator for server discovery and auth
		oc = client.NewOrchestratorClient(orchestratorURL)
		discovery, err := client.NewServerDiscoveryFromOrchestrator(oc)
		if err != nil {
			return fmt.Errorf("orchestrator server discovery failed: %w", err)
		}

		if serverID != "" {
			server, err = discovery.GetServer(serverID)
		} else {
			server, err = discovery.DiscoverBest()
		}
		if err != nil {
			return fmt.Errorf("server discovery failed: %w", err)
		}

		// Get test token from orchestrator
		authToken, testID, err = oc.RequestTestToken(server.ID)
		if err != nil {
			return fmt.Errorf("failed to get test token: %w", err)
		}
		fmt.Printf("Test ID: %s\n", testID)
	} else {
		// Standalone mode: use registry file
		discovery := client.NewServerDiscovery(registryURL)

		if serverID != "" {
			server, err = discovery.GetServer(serverID)
		} else {
			server, err = discovery.DiscoverBest()
		}
		if err != nil {
			return fmt.Errorf("server discovery failed: %w", err)
		}
	}

	// Create mode-specific configuration
	config := protocol.ConfigForMode(testMode, appTests)
	config.AuthToken = authToken // empty in standalone mode = no-op
	config.TestID = testID       // empty in standalone mode = no-op
	engine := client.NewMeasurementEngine(server, &config)

	// Run tests
	results, err := engine.RunTests(skipTests)
	if err != nil {
		return fmt.Errorf("test execution failed: %w", err)
	}

	// Display results
	switch format {
	case "json":
		client.DisplayJSON(results)
	case "csv":
		client.DisplayCSV(results)
	default:
		client.DisplayText(results)
	}

	// Submit results to orchestrator if in orchestrated mode
	if oc != nil {
		if err := oc.SubmitResults(authToken, results); err != nil {
			return fmt.Errorf("failed to submit results: %w", err)
		}
		fmt.Printf("Results submitted (test ID: %s)\n", testID)
	}

	return nil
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
