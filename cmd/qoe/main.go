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

	rootCmd := &cobra.Command{
		Use:   "qoe",
		Short: "Network quality measurement tool",
	}

	testCmd := &cobra.Command{
		Use:   "test",
		Short: "Run network quality test",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTest(serverID, registryURL, outputFormat, skipTests, mode, apps)
		},
	}

	testCmd.Flags().StringVar(&mode, "mode", "", "Test mode: quality, speed, application (REQUIRED)")
	testCmd.Flags().StringVar(&apps, "apps", "", "Application tests (for --mode=application): streaming, gaming, conference (comma-separated)")
	testCmd.Flags().StringVar(&serverID, "server", "", "Server ID to test against")
	testCmd.Flags().StringVar(&registryURL, "registry", "config/servers.json", "Server registry URL or file")
	testCmd.Flags().StringVar(&outputFormat, "format", "text", "Output format (text, json, csv)")
	testCmd.Flags().StringSliceVar(&skipTests, "skip", []string{}, "Tests to skip (download,upload,latency,packet-loss)")
	testCmd.MarkFlagRequired("mode")

	serversCmd := &cobra.Command{
		Use:   "servers",
		Short: "List available servers",
		Run: func(cmd *cobra.Command, args []string) {
			listServers(registryURL)
		},
	}

	serversCmd.Flags().StringVar(&registryURL, "registry", "config/servers.json", "Server registry URL or file")

	rootCmd.AddCommand(testCmd, serversCmd)
	rootCmd.Execute()
}

func runTest(serverID, registryURL, format string, skipTests []string, mode string, apps string) error {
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

	// Load server registry
	discovery := client.NewServerDiscovery(registryURL)

	var server *protocol.ServerInfo
	var err error

	if serverID != "" {
		server, err = discovery.GetServer(serverID)
	} else {
		server, err = discovery.DiscoverBest()
	}

	if err != nil {
		return fmt.Errorf("server discovery failed: %w", err)
	}

	// Create mode-specific configuration
	config := protocol.ConfigForMode(testMode, appTests)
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

	return nil
}

func listServers(registryURL string) {
	discovery := client.NewServerDiscovery(registryURL)
	servers := discovery.ListServers()

	for _, server := range servers {
		fmt.Printf("%s: %s (%s)\n", server.ID, server.Name, server.Country)
	}
}
