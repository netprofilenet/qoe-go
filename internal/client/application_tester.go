package client

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/netprofile/qoe-go/internal/common"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// ApplicationTester measures application-specific performance
type ApplicationTester struct {
	serverInfo *protocol.ServerInfo
	config     *protocol.TestConfig
	client     *http.Client
	testStart  time.Time
}

// NewApplicationTester creates a new application tester
func NewApplicationTester(server *protocol.ServerInfo, config *protocol.TestConfig) *ApplicationTester {
	return &ApplicationTester{
		serverInfo: server,
		config:     config,
		client: &http.Client{
			Timeout: 60 * time.Second, // Longer timeout for application tests
		},
		testStart: time.Now(),
	}
}

// MeasureStreaming tests video streaming capability with adaptive bitrate
func (at *ApplicationTester) MeasureStreaming() (*protocol.StreamingResult, error) {
	// Adaptive bitrate ladder (Mbps)
	bitrates := []float64{5, 10, 25, 50, 100}
	currentBitrateIndex := 0
	stableDuration := 0.0
	rebufferEvents := 0
	totalTime := 0.0
	healthyBufferTime := 0.0
	maxSustainedBitrate := bitrates[0]

	// Startup latency measurement
	startupStart := time.Now()
	url := fmt.Sprintf("%s/__down?bytes=%d", at.serverInfo.HTTPURL, 100000) // 100KB for startup
	resp, err := doGet(at.client, url, at.config.AuthToken)
	if err != nil {
		return nil, fmt.Errorf("startup test failed: %w", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	startupLatencyMs := float64(time.Since(startupStart).Microseconds()) / 1000.0

	// Main streaming test (30 seconds)
	testStart := time.Now()
	interval := 500 * time.Millisecond

	for time.Since(testStart) < 30*time.Second {
		targetBitrateBps := bitrates[currentBitrateIndex] * 1_000_000
		chunkSize := uint64((targetBitrateBps / 8) * interval.Seconds())

		chunkStart := time.Now()
		url := fmt.Sprintf("%s/__down?bytes=%d", at.serverInfo.HTTPURL, chunkSize)
		resp, err := doGet(at.client, url, at.config.AuthToken)
		if err != nil {
			rebufferEvents++
			stableDuration = 0
			continue
		}

		bytesRead, err := io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		if err != nil {
			rebufferEvents++
			stableDuration = 0
			continue
		}

		chunkDuration := time.Since(chunkStart).Seconds()
		achievedBitrate := (float64(bytesRead) * 8) / chunkDuration / 1_000_000 // Mbps

		totalTime += chunkDuration

		// Check if current bitrate is sustained
		if achievedBitrate >= bitrates[currentBitrateIndex] {
			stableDuration += chunkDuration
			healthyBufferTime += chunkDuration

			// Update max sustained bitrate
			if bitrates[currentBitrateIndex] > maxSustainedBitrate {
				maxSustainedBitrate = bitrates[currentBitrateIndex]
			}

			// Try to increase bitrate if stable for 5 seconds
			if stableDuration >= 5.0 && currentBitrateIndex < len(bitrates)-1 {
				currentBitrateIndex++
				stableDuration = 0
			}
		} else {
			// Buffering event
			rebufferEvents++
			stableDuration = 0
		}
	}

	// Calculate buffer health percentage
	bufferHealthPercent := 0.0
	if totalTime > 0 {
		bufferHealthPercent = (healthyBufferTime / totalTime) * 100
	}

	// Predict quality based on max sustained bitrate
	qualityPrediction := "480p"
	if maxSustainedBitrate >= 25 {
		qualityPrediction = "4K"
	} else if maxSustainedBitrate >= 5 {
		qualityPrediction = "1080p"
	} else if maxSustainedBitrate >= 2.5 {
		qualityPrediction = "720p"
	}

	return &protocol.StreamingResult{
		MaxSustainedBitrateMbps: maxSustainedBitrate,
		StartupLatencyMs:        startupLatencyMs,
		RebufferEvents:          rebufferEvents,
		BufferHealthPercent:     bufferHealthPercent,
		QualityPrediction:       qualityPrediction,
	}, nil
}

// MeasureGaming tests competitive gaming performance with focus on latency consistency
func (at *ApplicationTester) MeasureGaming() (*protocol.GamingResult, error) {
	var latencies []float64
	jitterSpikes := 0

	// Start background download (1MB/s sustained) to simulate game traffic
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Download 1MB chunk
				url := fmt.Sprintf("%s/__down?bytes=%d", at.serverInfo.HTTPURL, 1_000_000)
				resp, err := doGet(at.client, url, at.config.AuthToken)
				if err == nil {
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}
		}
	}()

	// Measure latency 200 times over 20 seconds (every 100ms)
	url := fmt.Sprintf("%s/__latency", at.serverInfo.HTTPURL)
	count := 200
	interval := 100 * time.Millisecond

	for i := 0; i < count; i++ {
		start := time.Now()
		resp, err := doGet(at.client, url, at.config.AuthToken)
		if err != nil {
			time.Sleep(interval)
			continue
		}
		resp.Body.Close()

		latency := float64(time.Since(start).Microseconds()) / 1000.0
		latencies = append(latencies, latency)

		// Detect jitter spikes (>20ms variation from previous)
		if len(latencies) > 1 {
			prev := latencies[len(latencies)-2]
			if math.Abs(latency-prev) > 20.0 {
				jitterSpikes++
			}
		}

		time.Sleep(interval)
	}

	// Stop background download
	cancel()

	if len(latencies) == 0 {
		return nil, fmt.Errorf("no latency measurements collected")
	}

	// Calculate statistics
	stats := common.CalculateStatistics(latencies)

	// Calculate jitter (standard deviation)
	jitterStdDev := stats.StdDev

	// Measure packet loss with burst detection
	packetLossTester := NewPacketLossTester(at.serverInfo, at.config)
	packetLossResult, err := packetLossTester.Measure()
	packetLossBursts := 0
	if err == nil {
		// Detect burst patterns (consecutive lost packets)
		consecutive := 0
		for _, pkt := range packetLossResult.Packets {
			if pkt.ReceivedTimestampUs == nil {
				consecutive++
				if consecutive >= 3 {
					packetLossBursts++
					consecutive = 0
				}
			} else {
				consecutive = 0
			}
		}
	}

	// Calculate gaming score
	gamingScore := "Poor"
	p99 := stats.P90 // Approximate P99 with P90 for now
	if len(latencies) >= 100 {
		sorted := stats.Samples
		p99Index := int(float64(len(sorted)) * 0.99)
		if p99Index < len(sorted) {
			p99 = sorted[p99Index]
		}
	}

	packetLossPercent := 0.0
	if packetLossResult != nil {
		packetLossPercent = packetLossResult.LossRatio * 100
	}

	if p99 < 30 && packetLossPercent < 1 {
		gamingScore = "Good"
	} else if p99 < 50 && packetLossPercent < 3 {
		gamingScore = "Fair"
	}

	return &protocol.GamingResult{
		LatencyMinMs:      stats.Min,
		LatencyP50Ms:      stats.Median,
		LatencyP95Ms:      stats.P90,  // Using P90 as approximation
		LatencyP99Ms:      p99,
		LatencyMaxMs:      stats.Max,
		JitterStdDevMs:    jitterStdDev,
		JitterSpikesCount: jitterSpikes,
		PacketLossBursts:  packetLossBursts,
		GamingScore:       gamingScore,
	}, nil
}

// MeasureConference tests video conferencing with bidirectional simultaneous transfer
func (at *ApplicationTester) MeasureConference() (*protocol.ConferenceResult, error) {
	targetBitrateMbps := 2.0 // 2 Mbps each direction
	targetBitrateBps := targetBitrateMbps * 1_000_000
	duration := 30 * time.Second
	interval := 200 * time.Millisecond

	var uploadRates []float64
	var downloadRates []float64
	var latencies []float64

	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()

	// Start bidirectional transfer workers
	var wg sync.WaitGroup
	var mu sync.Mutex

	// Upload worker
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		chunkSize := uint64((targetBitrateBps / 8) * interval.Seconds())
		data := make([]byte, chunkSize)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				start := time.Now()
				url := fmt.Sprintf("%s/__up", at.serverInfo.HTTPURL)
				resp, err := doPost(at.client, url, bytes.NewReader(data), "application/octet-stream", at.config.AuthToken)
				if err != nil {
					continue
				}
				resp.Body.Close()

				elapsed := time.Since(start).Seconds()
				rateMbps := (float64(chunkSize) * 8) / elapsed / 1_000_000

				mu.Lock()
				uploadRates = append(uploadRates, rateMbps)
				mu.Unlock()
			}
		}
	}()

	// Download worker
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		chunkSize := uint64((targetBitrateBps / 8) * interval.Seconds())

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				start := time.Now()
				url := fmt.Sprintf("%s/__down?bytes=%d", at.serverInfo.HTTPURL, chunkSize)
				resp, err := doGet(at.client, url, at.config.AuthToken)
				if err != nil {
					continue
				}

				bytesRead, err := io.Copy(io.Discard, resp.Body)
				resp.Body.Close()

				if err != nil {
					continue
				}

				elapsed := time.Since(start).Seconds()
				rateMbps := (float64(bytesRead) * 8) / elapsed / 1_000_000

				mu.Lock()
				downloadRates = append(downloadRates, rateMbps)
				mu.Unlock()
			}
		}
	}()

	// Latency worker
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		url := fmt.Sprintf("%s/__latency", at.serverInfo.HTTPURL)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				start := time.Now()
				resp, err := doGet(at.client, url, at.config.AuthToken)
				if err != nil {
					continue
				}
				resp.Body.Close()

				latency := float64(time.Since(start).Microseconds()) / 1000.0

				mu.Lock()
				latencies = append(latencies, latency)
				mu.Unlock()
			}
		}
	}()

	// Wait for test completion
	wg.Wait()

	// Calculate results
	uploadSustained := 0.0
	if len(uploadRates) > 0 {
		uploadStats := common.CalculateStatistics(uploadRates)
		uploadSustained = uploadStats.Mean
	}

	downloadSustained := 0.0
	if len(downloadRates) > 0 {
		downloadStats := common.CalculateStatistics(downloadRates)
		downloadSustained = downloadStats.Mean
	}

	bidirectionalLatency := 0.0
	if len(latencies) > 0 {
		latencyStats := common.CalculateStatistics(latencies)
		bidirectionalLatency = latencyStats.Median
	}

	// Calculate symmetry ratio
	symmetryRatio := 0.0
	if uploadSustained > 0 && downloadSustained > 0 {
		min := math.Min(uploadSustained, downloadSustained)
		max := math.Max(uploadSustained, downloadSustained)
		symmetryRatio = min / max
	}

	// Calculate conference score
	conferenceScore := "Poor"
	if uploadSustained > 2 && downloadSustained > 2 && bidirectionalLatency < 150 {
		conferenceScore = "Good"
	} else if uploadSustained > 1 && downloadSustained > 1 {
		conferenceScore = "Fair"
	}

	return &protocol.ConferenceResult{
		UploadSustainedMbps:    uploadSustained,
		DownloadSustainedMbps:  downloadSustained,
		BidirectionalLatencyMs: bidirectionalLatency,
		SymmetryRatio:          symmetryRatio,
		ConferenceScore:        conferenceScore,
	}, nil
}
