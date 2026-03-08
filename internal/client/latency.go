package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/netprofile/qoe-go/internal/common"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// LatencyTester measures latency
type LatencyTester struct {
	serverInfo *protocol.ServerInfo
	config     *protocol.TestConfig
	client     *http.Client
	testStart  time.Time
}

// NewLatencyTester creates a new latency tester
func NewLatencyTester(server *protocol.ServerInfo, config *protocol.TestConfig) *LatencyTester {
	return &LatencyTester{
		serverInfo: server,
		config:     config,
		client: &http.Client{
			Timeout: config.LatencyTimeout,
		},
		testStart: time.Now(),
	}
}

// MeasureIdle measures idle latency
func (lt *LatencyTester) MeasureIdle() ([]protocol.LatencySample, error) {
	var samples []protocol.LatencySample

	url := fmt.Sprintf("%s/__latency", lt.serverInfo.HTTPURL)

	for i := 0; i < lt.config.IdleLatencyCount; i++ {
		start := time.Now()

		resp, err := doGet(lt.client, url, lt.config.AuthToken)
		if err != nil {
			continue
		}
		resp.Body.Close()

		rtt := time.Since(start)
		timestampMs := time.Since(lt.testStart).Seconds() * 1000

		samples = append(samples, protocol.LatencySample{
			TimestampMs: timestampMs,
			LatencyMs:   float64(rtt.Microseconds()) / 1000.0,
		})

		time.Sleep(100 * time.Millisecond)
	}

	return samples, nil
}

// MeasureLoaded measures loaded latency concurrently
func (lt *LatencyTester) MeasureLoaded(ctx context.Context) ([]protocol.LatencySample, error) {
	var samples []protocol.LatencySample

	url := fmt.Sprintf("%s/__latency", lt.serverInfo.HTTPURL)
	ticker := time.NewTicker(lt.config.LoadedLatencyThrottle)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return samples, nil
		case <-ticker.C:
			start := time.Now()

			resp, err := doGet(lt.client, url, lt.config.AuthToken)
			if err != nil {
				continue
			}
			resp.Body.Close()

			rtt := time.Since(start)
			timestampMs := time.Since(lt.testStart).Seconds() * 1000

			samples = append(samples, protocol.LatencySample{
				TimestampMs: timestampMs,
				LatencyMs:   float64(rtt.Microseconds()) / 1000.0,
			})
		}
	}
}

// BuildResult creates latency result from samples
func (lt *LatencyTester) BuildResult(idleSamples, loadedSamples []protocol.LatencySample) protocol.LatencyResult {
	idleRTTs := extractLatencies(idleSamples)
	loadedRTTs := extractLatencies(loadedSamples)

	idleStats := common.CalculateStatistics(idleRTTs)
	loadedStats := common.CalculateStatistics(loadedRTTs)

	jitter := common.CalculateJitter(append(idleRTTs, loadedRTTs...))
	bufferbloat := loadedStats.Median - idleStats.Median

	return protocol.LatencyResult{
		IdleLatencyMs:   idleStats.Median,
		LoadedLatencyMs: loadedStats.Median,
		JitterMs:        jitter,
		BufferbloatMs:   bufferbloat,
		IdleStats:       idleStats,
		LoadedStats:     loadedStats,
		IdleSamples:     idleSamples,
		LoadedSamples:   loadedSamples,
	}
}

// BuildResultWithSeparation creates latency result with separate download/upload tracking
func (lt *LatencyTester) BuildResultWithSeparation(
	idleSamples, downloadSamples, uploadSamples []protocol.LatencySample,
) protocol.LatencyResult {
	idleRTTs := extractLatencies(idleSamples)
	downloadRTTs := extractLatencies(downloadSamples)
	uploadRTTs := extractLatencies(uploadSamples)
	allLoadedRTTs := append(append([]float64{}, downloadRTTs...), uploadRTTs...)

	idleStats := common.CalculateStatistics(idleRTTs)
	downloadStats := common.CalculateStatistics(downloadRTTs)
	uploadStats := common.CalculateStatistics(uploadRTTs)
	loadedStats := common.CalculateStatistics(allLoadedRTTs)

	jitter := common.CalculateJitter(append(idleRTTs, allLoadedRTTs...))
	bufferbloat := loadedStats.Median - idleStats.Median

	// Combine samples for backward compatibility
	allLoadedSamples := append(append([]protocol.LatencySample{}, downloadSamples...), uploadSamples...)

	return protocol.LatencyResult{
		IdleLatencyMs:        idleStats.Median,
		LoadedLatencyMs:      loadedStats.Median,
		JitterMs:             jitter,
		BufferbloatMs:        bufferbloat,
		IdleStats:            idleStats,
		LoadedStats:          loadedStats,
		DownloadLatencyStats: downloadStats,
		UploadLatencyStats:   uploadStats,
		IdleSamples:          idleSamples,
		LoadedSamples:        allLoadedSamples,
		DownloadSamples:      downloadSamples,
		UploadSamples:        uploadSamples,
	}
}

func extractLatencies(samples []protocol.LatencySample) []float64 {
	result := make([]float64, len(samples))
	for i, s := range samples {
		result[i] = s.LatencyMs
	}
	return result
}
