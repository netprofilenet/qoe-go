package client

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// DisplayText shows results in colored text format
func DisplayText(results *protocol.TestResults) {
	cyan := color.New(color.FgCyan).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	red := color.New(color.FgRed).SprintFunc()

	fmt.Printf("\n%s\n", cyan("=== Network Quality Test Results ==="))
	fmt.Printf("Mode: %s\n", results.Mode)
	fmt.Printf("Server: %s (%s)\n\n", results.ServerInfo.Name, results.ServerInfo.ID)

	fmt.Printf("%s\n", cyan("Download:"))
	fmt.Printf("  Bandwidth: %s Mbps\n", green(fmt.Sprintf("%.2f", results.Download.BandwidthMbps)))
	fmt.Printf("  Range: %.2f - %.2f Mbps\n", results.Download.Statistics.Min/1e6, results.Download.Statistics.Max/1e6)

	fmt.Printf("\n%s\n", cyan("Upload:"))
	fmt.Printf("  Bandwidth: %s Mbps\n", green(fmt.Sprintf("%.2f", results.Upload.BandwidthMbps)))
	fmt.Printf("  Range: %.2f - %.2f Mbps\n", results.Upload.Statistics.Min/1e6, results.Upload.Statistics.Max/1e6)

	fmt.Printf("\n%s\n", cyan("Latency:"))
	fmt.Printf("  Idle: %s ms\n", green(fmt.Sprintf("%.2f", results.Latency.IdleLatencyMs)))
	fmt.Printf("  Loaded: %s ms\n", yellow(fmt.Sprintf("%.2f", results.Latency.LoadedLatencyMs)))
	fmt.Printf("  Jitter: %.2f ms\n", results.Latency.JitterMs)

	bufferbloatColor := green
	if results.Latency.BufferbloatMs > 50 {
		bufferbloatColor = red
	} else if results.Latency.BufferbloatMs > 20 {
		bufferbloatColor = yellow
	}
	fmt.Printf("  Bufferbloat: %s ms\n", bufferbloatColor(fmt.Sprintf("%.2f", results.Latency.BufferbloatMs)))

	fmt.Printf("\n%s\n", cyan("Packet Loss:"))
	lossColor := green
	if results.PacketLoss.LossRatio > 0.05 {
		lossColor = red
	} else if results.PacketLoss.LossRatio > 0.01 {
		lossColor = yellow
	}
	fmt.Printf("  Loss: %s (%d/%d packets)\n",
		lossColor(fmt.Sprintf("%.2f%%", results.PacketLoss.LossRatio*100)),
		results.PacketLoss.PacketsReceived,
		results.PacketLoss.PacketsSent)
	fmt.Printf("  Avg RTT: %.2f ms\n", results.PacketLoss.AverageRTTMs)

	fmt.Printf("\n%s\n", cyan("Activity Ratings:"))
	fmt.Printf("  Video Streaming: %s\n", colorRating(results.ActivityRatings.VideoStreaming))
	fmt.Printf("  Online Gaming: %s\n", colorRating(results.ActivityRatings.OnlineGaming))
	fmt.Printf("  Video Chatting: %s\n", colorRating(results.ActivityRatings.VideoChatting))

	// Quality score for quality mode only
	if results.Mode == protocol.ModeQuality && results.QualityScore > 0 {
		fmt.Printf("\n%s %s/100\n\n", cyan("Quality Score:"), green(fmt.Sprintf("%.0f", results.QualityScore)))
	}

	// Application mode results
	if results.Mode == protocol.ModeApplication && results.ApplicationResults != nil {
		displayApplicationResults(results.ApplicationResults, cyan, green, yellow, red)
	}
}

func displayApplicationResults(appResults *protocol.ApplicationResults, cyan, green, yellow, red func(...interface{}) string) {
	fmt.Printf("\n%s\n", cyan("=== Application Test Results ==="))

	// Streaming results
	if appResults.StreamingResult != nil {
		fmt.Printf("\n%s\n", cyan("Video Streaming:"))
		fmt.Printf("  Quality Prediction: %s\n", colorQuality(appResults.StreamingResult.QualityPrediction, green, yellow, red))
		fmt.Printf("  Max Sustained Bitrate: %s Mbps\n", green(fmt.Sprintf("%.2f", appResults.StreamingResult.MaxSustainedBitrateMbps)))
		fmt.Printf("  Startup Latency: %.2f ms\n", appResults.StreamingResult.StartupLatencyMs)
		fmt.Printf("  Rebuffer Events: %d\n", appResults.StreamingResult.RebufferEvents)
		fmt.Printf("  Buffer Health: %.1f%%\n", appResults.StreamingResult.BufferHealthPercent)
	}

	// Gaming results
	if appResults.GamingResult != nil {
		fmt.Printf("\n%s\n", cyan("Gaming:"))
		fmt.Printf("  Gaming Score: %s\n", colorRating(appResults.GamingResult.GamingScore))
		fmt.Printf("  P99 Latency: %s ms\n", green(fmt.Sprintf("%.2f", appResults.GamingResult.LatencyP99Ms)))
		fmt.Printf("  Latency Range: %.2f - %.2f ms\n", appResults.GamingResult.LatencyMinMs, appResults.GamingResult.LatencyMaxMs)
		fmt.Printf("  Jitter (StdDev): %.2f ms\n", appResults.GamingResult.JitterStdDevMs)
		fmt.Printf("  Jitter Spikes: %d\n", appResults.GamingResult.JitterSpikesCount)
		fmt.Printf("  Packet Loss Bursts: %d\n", appResults.GamingResult.PacketLossBursts)
	}

	// Conference results
	if appResults.ConferenceResult != nil {
		fmt.Printf("\n%s\n", cyan("Video Conferencing:"))
		fmt.Printf("  Conference Score: %s\n", colorRating(appResults.ConferenceResult.ConferenceScore))
		fmt.Printf("  Upload: %s Mbps\n", green(fmt.Sprintf("%.2f", appResults.ConferenceResult.UploadSustainedMbps)))
		fmt.Printf("  Download: %s Mbps\n", green(fmt.Sprintf("%.2f", appResults.ConferenceResult.DownloadSustainedMbps)))
		fmt.Printf("  Bidirectional Latency: %.2f ms\n", appResults.ConferenceResult.BidirectionalLatencyMs)
		fmt.Printf("  Symmetry Ratio: %.2f\n", appResults.ConferenceResult.SymmetryRatio)
	}

	fmt.Println()
}

func colorQuality(quality string, green, yellow, red func(...interface{}) string) string {
	switch quality {
	case "4K", "1080p":
		return green(quality)
	case "720p":
		return yellow(quality)
	default:
		return red(quality)
	}
}

func colorRating(rating string) string {
	switch rating {
	case "Good":
		return color.New(color.FgGreen).Sprint(rating)
	case "Fair":
		return color.New(color.FgYellow).Sprint(rating)
	default:
		return color.New(color.FgRed).Sprint(rating)
	}
}

// DisplayJSON outputs results in JSON format
func DisplayJSON(results *protocol.TestResults) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(results); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
	}
}

// DisplayCSV outputs results in CSV format
func DisplayCSV(results *protocol.TestResults) {
	w := csv.NewWriter(os.Stdout)
	defer w.Flush()

	w.Write([]string{"Metric", "Value"})
	w.Write([]string{"Mode", string(results.Mode)})

	// Common metrics for all modes
	if results.Download.BandwidthMbps > 0 {
		w.Write([]string{"Download (Mbps)", fmt.Sprintf("%.2f", results.Download.BandwidthMbps)})
	}
	if results.Upload.BandwidthMbps > 0 {
		w.Write([]string{"Upload (Mbps)", fmt.Sprintf("%.2f", results.Upload.BandwidthMbps)})
	}
	if results.Latency.IdleLatencyMs > 0 {
		w.Write([]string{"Idle Latency (ms)", fmt.Sprintf("%.2f", results.Latency.IdleLatencyMs)})
	}
	if results.Latency.LoadedLatencyMs > 0 {
		w.Write([]string{"Loaded Latency (ms)", fmt.Sprintf("%.2f", results.Latency.LoadedLatencyMs)})
		w.Write([]string{"Jitter (ms)", fmt.Sprintf("%.2f", results.Latency.JitterMs)})
		w.Write([]string{"Bufferbloat (ms)", fmt.Sprintf("%.2f", results.Latency.BufferbloatMs)})
	}
	if results.PacketLoss.PacketsSent > 0 {
		w.Write([]string{"Packet Loss (%)", fmt.Sprintf("%.2f", results.PacketLoss.LossRatio*100)})
	}

	// Quality mode specific
	if results.Mode == protocol.ModeQuality {
		w.Write([]string{"Quality Score", fmt.Sprintf("%.0f", results.QualityScore)})
		w.Write([]string{"Video Streaming Rating", results.ActivityRatings.VideoStreaming})
		w.Write([]string{"Online Gaming Rating", results.ActivityRatings.OnlineGaming})
		w.Write([]string{"Video Chatting Rating", results.ActivityRatings.VideoChatting})
	}

	// Application mode specific
	if results.Mode == protocol.ModeApplication && results.ApplicationResults != nil {
		if results.ApplicationResults.StreamingResult != nil {
			s := results.ApplicationResults.StreamingResult
			w.Write([]string{"Streaming Quality Prediction", s.QualityPrediction})
			w.Write([]string{"Streaming Max Bitrate (Mbps)", fmt.Sprintf("%.2f", s.MaxSustainedBitrateMbps)})
			w.Write([]string{"Streaming Startup Latency (ms)", fmt.Sprintf("%.2f", s.StartupLatencyMs)})
			w.Write([]string{"Streaming Rebuffer Events", fmt.Sprintf("%d", s.RebufferEvents)})
			w.Write([]string{"Streaming Buffer Health (%)", fmt.Sprintf("%.1f", s.BufferHealthPercent)})
		}
		if results.ApplicationResults.GamingResult != nil {
			g := results.ApplicationResults.GamingResult
			w.Write([]string{"Gaming Score", g.GamingScore})
			w.Write([]string{"Gaming P99 Latency (ms)", fmt.Sprintf("%.2f", g.LatencyP99Ms)})
			w.Write([]string{"Gaming Min Latency (ms)", fmt.Sprintf("%.2f", g.LatencyMinMs)})
			w.Write([]string{"Gaming Max Latency (ms)", fmt.Sprintf("%.2f", g.LatencyMaxMs)})
			w.Write([]string{"Gaming Jitter StdDev (ms)", fmt.Sprintf("%.2f", g.JitterStdDevMs)})
			w.Write([]string{"Gaming Jitter Spikes", fmt.Sprintf("%d", g.JitterSpikesCount)})
		}
		if results.ApplicationResults.ConferenceResult != nil {
			c := results.ApplicationResults.ConferenceResult
			w.Write([]string{"Conference Score", c.ConferenceScore})
			w.Write([]string{"Conference Upload (Mbps)", fmt.Sprintf("%.2f", c.UploadSustainedMbps)})
			w.Write([]string{"Conference Download (Mbps)", fmt.Sprintf("%.2f", c.DownloadSustainedMbps)})
			w.Write([]string{"Conference Bidirectional Latency (ms)", fmt.Sprintf("%.2f", c.BidirectionalLatencyMs)})
			w.Write([]string{"Conference Symmetry Ratio", fmt.Sprintf("%.2f", c.SymmetryRatio)})
		}
	}
}
