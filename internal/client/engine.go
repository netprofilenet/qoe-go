package client

import (
	"context"
	"fmt"
	"os"

	"github.com/netprofile/qoe-go/internal/protocol"
)

// MeasurementEngine orchestrates all tests
type MeasurementEngine struct {
	serverInfo *protocol.ServerInfo
	config     *protocol.TestConfig
}

// NewMeasurementEngine creates a new measurement engine
func NewMeasurementEngine(server *protocol.ServerInfo, config *protocol.TestConfig) *MeasurementEngine {
	return &MeasurementEngine{
		serverInfo: server,
		config:     config,
	}
}

// RunTests executes all measurements based on the configured mode
func (me *MeasurementEngine) RunTests(skip []string) (*protocol.TestResults, error) {
	switch me.config.Mode {
	case protocol.ModeQuality:
		return me.runQualityMode(skip)
	case protocol.ModeSpeed:
		return me.runSpeedMode(skip)
	case protocol.ModeApplication:
		return me.runApplicationMode(skip)
	default:
		return nil, fmt.Errorf("unknown mode: %s", me.config.Mode)
	}
}

// runQualityMode runs quality mode tests (Cloudflare-style)
func (me *MeasurementEngine) runQualityMode(skip []string) (*protocol.TestResults, error) {
	skipMap := make(map[string]bool)
	for _, s := range skip {
		skipMap[s] = true
	}

	results := &protocol.TestResults{
		Mode:       protocol.ModeQuality,
		ServerInfo: *me.serverInfo,
	}

	var idleSamples []protocol.LatencySample
	var downloadLatencySamples []protocol.LatencySample
	var uploadLatencySamples []protocol.LatencySample

	// 1. Measure idle latency
	if !skipMap["latency"] {
		fmt.Fprintln(os.Stderr, "Measuring idle latency...")
		latencyTester := NewLatencyTester(me.serverInfo, me.config)
		var err error
		idleSamples, err = latencyTester.MeasureIdle()
		if err != nil {
			return nil, fmt.Errorf("idle latency measurement failed: %w", err)
		}

		// 2. Measure download bandwidth with concurrent latency
		if !skipMap["download"] {
			fmt.Fprintln(os.Stderr, "Measuring download bandwidth...")

			// Start download latency measurement
			ctx, cancel := context.WithCancel(context.Background())
			downloadLatencyCh := make(chan []protocol.LatencySample)

			go func() {
				samples, _ := latencyTester.MeasureLoaded(ctx)
				downloadLatencyCh <- samples
			}()

			// Run download test
			bandwidthTester := NewBandwidthTester(me.serverInfo, me.config)
			download, err := bandwidthTester.MeasureDownload()
			if err != nil {
				cancel()
				return nil, fmt.Errorf("download measurement failed: %w", err)
			}
			results.Download = *download

			// Stop download latency measurement
			cancel()
			downloadLatencySamples = <-downloadLatencyCh
		}

		// 3. Measure upload bandwidth with concurrent latency
		if !skipMap["upload"] {
			fmt.Fprintln(os.Stderr, "Measuring upload bandwidth...")

			// Start upload latency measurement
			ctx, cancel := context.WithCancel(context.Background())
			uploadLatencyCh := make(chan []protocol.LatencySample)

			go func() {
				samples, _ := latencyTester.MeasureLoaded(ctx)
				uploadLatencyCh <- samples
			}()

			// Run upload test
			bandwidthTester := NewBandwidthTester(me.serverInfo, me.config)
			upload, err := bandwidthTester.MeasureUpload()
			if err != nil {
				cancel()
				return nil, fmt.Errorf("upload measurement failed: %w", err)
			}
			results.Upload = *upload

			// Stop upload latency measurement
			cancel()
			uploadLatencySamples = <-uploadLatencyCh
		}

		// Build latency result with separation
		results.Latency = latencyTester.BuildResultWithSeparation(
			idleSamples,
			downloadLatencySamples,
			uploadLatencySamples,
		)
	}

	// 4. Measure packet loss
	if !skipMap["packet-loss"] {
		fmt.Fprintln(os.Stderr, "Measuring packet loss...")
		packetLossTester := NewPacketLossTester(me.serverInfo, me.config)
		packetLoss, err := packetLossTester.Measure()
		if err != nil {
			return nil, fmt.Errorf("packet loss measurement failed: %w", err)
		}
		results.PacketLoss = *packetLoss
	}

	// Calculate quality score and activity ratings
	results.QualityScore = calculateQualityScore(results)
	results.ActivityRatings = calculateActivityRatings(results)

	return results, nil
}

func calculateQualityScore(results *protocol.TestResults) float64 {
	score := 100.0

	// Deduct for high latency (>100ms = -20 points)
	if results.Latency.IdleLatencyMs > 100 {
		score -= 20
	}

	// Deduct for bufferbloat (>50ms = -30 points)
	if results.Latency.BufferbloatMs > 50 {
		score -= 30
	}

	// Deduct for packet loss (>1% = -25 points)
	if results.PacketLoss.LossRatio > 0.01 {
		score -= 25
	}

	// Deduct for low bandwidth (<10 Mbps = -25 points)
	if results.Download.BandwidthMbps < 10 {
		score -= 25
	}

	if score < 0 {
		score = 0
	}

	return score
}

func calculateActivityRatings(results *protocol.TestResults) protocol.ActivityRatings {
	download := results.Download.BandwidthMbps
	latency := results.Latency.IdleLatencyMs
	jitter := results.Latency.JitterMs
	packetLoss := results.PacketLoss.LossRatio * 100

	return protocol.ActivityRatings{
		VideoStreaming: rateVideoStreaming(download, latency),
		OnlineGaming:   rateOnlineGaming(latency, jitter, packetLoss),
		VideoChatting:  rateVideoChatting(download, latency, packetLoss),
	}
}

func rateVideoStreaming(downloadMbps, latencyMs float64) string {
	if downloadMbps > 25 && latencyMs < 100 {
		return "Good"
	}
	if downloadMbps > 10 && latencyMs < 200 {
		return "Fair"
	}
	return "Poor"
}

func rateOnlineGaming(latencyMs, jitterMs, packetLoss float64) string {
	if latencyMs < 50 && jitterMs < 10 && packetLoss < 1 {
		return "Good"
	}
	if latencyMs < 100 && jitterMs < 20 && packetLoss < 3 {
		return "Fair"
	}
	return "Poor"
}

func rateVideoChatting(downloadMbps, latencyMs, packetLoss float64) string {
	if downloadMbps > 5 && latencyMs < 150 && packetLoss < 2 {
		return "Good"
	}
	if downloadMbps > 2 && latencyMs < 300 {
		return "Fair"
	}
	return "Poor"
}

// runSpeedMode runs speed mode tests (Ookla-style with parallel connections)
func (me *MeasurementEngine) runSpeedMode(skip []string) (*protocol.TestResults, error) {
	skipMap := make(map[string]bool)
	for _, s := range skip {
		skipMap[s] = true
	}

	results := &protocol.TestResults{
		Mode:       protocol.ModeSpeed,
		ServerInfo: *me.serverInfo,
	}

	speedTester := NewSpeedTester(me.serverInfo, me.config)

	// Measure download bandwidth with auto-scaling parallel connections
	if !skipMap["download"] {
		fmt.Fprintln(os.Stderr, "Measuring maximum download bandwidth...")
		download, err := speedTester.MeasureDownload()
		if err != nil {
			return nil, fmt.Errorf("download measurement failed: %w", err)
		}
		results.Download = *download
	}

	// Measure upload bandwidth with auto-scaling parallel connections
	if !skipMap["upload"] {
		fmt.Fprintln(os.Stderr, "Measuring maximum upload bandwidth...")
		upload, err := speedTester.MeasureUpload()
		if err != nil {
			return nil, fmt.Errorf("upload measurement failed: %w", err)
		}
		results.Upload = *upload
	}

	// Measure basic latency (idle only for speed mode)
	if !skipMap["latency"] {
		fmt.Fprintln(os.Stderr, "Measuring latency...")
		latencyTester := NewLatencyTester(me.serverInfo, me.config)
		idleSamples, err := latencyTester.MeasureIdle()
		if err != nil {
			return nil, fmt.Errorf("latency measurement failed: %w", err)
		}
		results.Latency = latencyTester.BuildResult(idleSamples, nil)
	}

	// Measure packet loss
	if !skipMap["packet-loss"] {
		fmt.Fprintln(os.Stderr, "Measuring packet loss...")
		packetLossTester := NewPacketLossTester(me.serverInfo, me.config)
		packetLoss, err := packetLossTester.Measure()
		if err != nil {
			return nil, fmt.Errorf("packet loss measurement failed: %w", err)
		}
		results.PacketLoss = *packetLoss
	}

	return results, nil
}

// runApplicationMode runs application-specific tests
func (me *MeasurementEngine) runApplicationMode(skip []string) (*protocol.TestResults, error) {
	skipMap := make(map[string]bool)
	for _, s := range skip {
		skipMap[s] = true
	}

	results := &protocol.TestResults{
		Mode:       protocol.ModeApplication,
		AppTests:   me.config.AppTests,
		ServerInfo: *me.serverInfo,
	}

	appTester := NewApplicationTester(me.serverInfo, me.config)
	appResults := &protocol.ApplicationResults{}

	// Run user-selected application tests
	for _, appTest := range me.config.AppTests {
		switch appTest {
		case protocol.AppStreaming:
			if !skipMap["streaming"] {
				fmt.Fprintln(os.Stderr, "Testing video streaming...")
				result, err := appTester.MeasureStreaming()
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: streaming test failed: %v\n", err)
				} else {
					appResults.StreamingResult = result
				}
			}

		case protocol.AppGaming:
			if !skipMap["gaming"] {
				fmt.Fprintln(os.Stderr, "Testing gaming performance...")
				result, err := appTester.MeasureGaming()
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: gaming test failed: %v\n", err)
				} else {
					appResults.GamingResult = result
				}
			}

		case protocol.AppConference:
			if !skipMap["conference"] {
				fmt.Fprintln(os.Stderr, "Testing video conferencing...")
				result, err := appTester.MeasureConference()
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: conference test failed: %v\n", err)
				} else {
					appResults.ConferenceResult = result
				}
			}
		}
	}

	results.ApplicationResults = appResults
	return results, nil
}
