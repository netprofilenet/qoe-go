package main

import (
	"context"
	"fmt"
	"log"

	qoe "github.com/netprofile/qoe-go"
)

func main() {
	client := qoe.NewClient()

	// Discover the best server from the local registry
	server, err := client.DiscoverBestServer("config/servers.json")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Testing against: %s (%s)\n", server.Name, server.Country)

	// Run quality test
	results, err := client.RunQualityTest(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("\nResults:\n")
	fmt.Printf("  Download:    %.1f Mbps\n", results.Download.BandwidthMbps)
	fmt.Printf("  Upload:      %.1f Mbps\n", results.Upload.BandwidthMbps)
	fmt.Printf("  Latency:     %.1f ms (idle), %.1f ms (loaded)\n",
		results.Latency.IdleLatencyMs, results.Latency.LoadedLatencyMs)
	fmt.Printf("  Bufferbloat: %.1f ms\n", results.Latency.BufferbloatMs)
	fmt.Printf("  Packet Loss: %.2f%%\n", results.PacketLoss.LossRatio*100)
	fmt.Printf("  Score:       %.0f/100\n", results.QualityScore)
	fmt.Printf("\nActivity Ratings:\n")
	fmt.Printf("  Video Streaming: %s\n", results.ActivityRatings.VideoStreaming)
	fmt.Printf("  Online Gaming:   %s\n", results.ActivityRatings.OnlineGaming)
	fmt.Printf("  Video Chat:      %s\n", results.ActivityRatings.VideoChatting)
}
