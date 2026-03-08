package client

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/netprofile/qoe-go/internal/common"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// SpeedTester measures maximum bandwidth using parallel connections
type SpeedTester struct {
	serverInfo *protocol.ServerInfo
	config     *protocol.TestConfig
	client     *http.Client
	testStart  time.Time
}

// NewSpeedTester creates a new speed tester
func NewSpeedTester(server *protocol.ServerInfo, config *protocol.TestConfig) *SpeedTester {
	return &SpeedTester{
		serverInfo: server,
		config:     config,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		testStart: time.Now(),
	}
}

// MeasureDownload measures download bandwidth with auto-scaling parallel connections
func (st *SpeedTester) MeasureDownload() (*protocol.BandwidthResult, error) {
	var allSamples []protocol.BandwidthSample
	var bandwidths []float64
	var testsBySize []protocol.TestSizeResult

	bestBandwidth := 0.0
	bestConnections := 1

	for _, testConfig := range st.config.DownloadTests {
		var sizeSamples []protocol.BandwidthSample
		var sizeBandwidths []float64

		// Auto-scale connections: 1, 2, 4, 8
		connections := 1
		for connections <= st.config.MaxConnections {
			sample, err := st.measureDownloadWithConnections(testConfig.Size, connections)
			if err != nil {
				connections *= 2
				continue
			}

			sizeSamples = append(sizeSamples, sample)
			sizeBandwidths = append(sizeBandwidths, sample.BandwidthBps)
			allSamples = append(allSamples, sample)
			bandwidths = append(bandwidths, sample.BandwidthBps)

			// Track best bandwidth
			if sample.BandwidthBps > bestBandwidth {
				bestBandwidth = sample.BandwidthBps
				bestConnections = connections
			}

			// Check if we should continue scaling
			if len(sizeBandwidths) > 1 {
				prev := sizeBandwidths[len(sizeBandwidths)-2]
				curr := sample.BandwidthBps
				improvement := (curr - prev) / prev

				// If improvement is less than 10%, stop scaling
				if improvement < 0.10 {
					break
				}
			}

			// Stop if duration threshold reached
			if sample.DurationMs >= float64(st.config.BandwidthFinishRequestDuration.Milliseconds()) {
				if len(sizeSamples) > 0 {
					testsBySize = append(testsBySize, protocol.TestSizeResult{
						Size:       testConfig.Size,
						Label:      fmt.Sprintf("%s (%dx)", testConfig.Label, connections),
						Samples:    sizeSamples,
						Statistics: common.CalculateStatistics(sizeBandwidths),
					})
				}
				goto done
			}

			connections *= 2
		}

		// Store results for this size
		if len(sizeSamples) > 0 {
			testsBySize = append(testsBySize, protocol.TestSizeResult{
				Size:       testConfig.Size,
				Label:      fmt.Sprintf("%s (%dx)", testConfig.Label, bestConnections),
				Samples:    sizeSamples,
				Statistics: common.CalculateStatistics(sizeBandwidths),
			})
		}
	}

done:
	if len(bandwidths) == 0 {
		return nil, fmt.Errorf("no successful measurements")
	}

	stats := common.CalculateStatistics(bandwidths)

	// For speed mode, use maximum bandwidth
	bandwidth := stats.Max

	return &protocol.BandwidthResult{
		BandwidthBps:  bandwidth,
		BandwidthMbps: bandwidth / 1_000_000,
		Statistics:    stats,
		Samples:       allSamples,
		TestsBySize:   testsBySize,
		Direction:     protocol.DirectionDownload,
	}, nil
}

// MeasureUpload measures upload bandwidth with auto-scaling parallel connections
func (st *SpeedTester) MeasureUpload() (*protocol.BandwidthResult, error) {
	var allSamples []protocol.BandwidthSample
	var bandwidths []float64
	var testsBySize []protocol.TestSizeResult

	bestBandwidth := 0.0
	bestConnections := 1

	for _, testConfig := range st.config.UploadTests {
		var sizeSamples []protocol.BandwidthSample
		var sizeBandwidths []float64

		// Auto-scale connections: 1, 2, 4, 8
		connections := 1
		for connections <= st.config.MaxConnections {
			sample, err := st.measureUploadWithConnections(testConfig.Size, connections)
			if err != nil {
				connections *= 2
				continue
			}

			sizeSamples = append(sizeSamples, sample)
			sizeBandwidths = append(sizeBandwidths, sample.BandwidthBps)
			allSamples = append(allSamples, sample)
			bandwidths = append(bandwidths, sample.BandwidthBps)

			// Track best bandwidth
			if sample.BandwidthBps > bestBandwidth {
				bestBandwidth = sample.BandwidthBps
				bestConnections = connections
			}

			// Check if we should continue scaling
			if len(sizeBandwidths) > 1 {
				prev := sizeBandwidths[len(sizeBandwidths)-2]
				curr := sample.BandwidthBps
				improvement := (curr - prev) / prev

				// If improvement is less than 10%, stop scaling
				if improvement < 0.10 {
					break
				}
			}

			// Stop if duration threshold reached
			if sample.DurationMs >= float64(st.config.BandwidthFinishRequestDuration.Milliseconds()) {
				if len(sizeSamples) > 0 {
					testsBySize = append(testsBySize, protocol.TestSizeResult{
						Size:       testConfig.Size,
						Label:      fmt.Sprintf("%s (%dx)", testConfig.Label, connections),
						Samples:    sizeSamples,
						Statistics: common.CalculateStatistics(sizeBandwidths),
					})
				}
				goto done
			}

			connections *= 2
		}

		// Store results for this size
		if len(sizeSamples) > 0 {
			testsBySize = append(testsBySize, protocol.TestSizeResult{
				Size:       testConfig.Size,
				Label:      fmt.Sprintf("%s (%dx)", testConfig.Label, bestConnections),
				Samples:    sizeSamples,
				Statistics: common.CalculateStatistics(sizeBandwidths),
			})
		}
	}

done:
	if len(bandwidths) == 0 {
		return nil, fmt.Errorf("no successful measurements")
	}

	stats := common.CalculateStatistics(bandwidths)

	// For speed mode, use maximum bandwidth
	bandwidth := stats.Max

	return &protocol.BandwidthResult{
		BandwidthBps:  bandwidth,
		BandwidthMbps: bandwidth / 1_000_000,
		Statistics:    stats,
		Samples:       allSamples,
		TestsBySize:   testsBySize,
		Direction:     protocol.DirectionUpload,
	}, nil
}

// measureDownloadWithConnections measures download with N parallel connections
func (st *SpeedTester) measureDownloadWithConnections(size uint64, connections int) (protocol.BandwidthSample, error) {
	url := fmt.Sprintf("%s/__down?bytes=%d", st.serverInfo.HTTPURL, size)

	var wg sync.WaitGroup
	var mu sync.Mutex
	totalBytes := uint64(0)
	errors := 0

	start := time.Now()

	// Launch parallel connections
	for i := 0; i < connections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			resp, err := doGet(st.client, url, st.config.AuthToken)
			if err != nil {
				mu.Lock()
				errors++
				mu.Unlock()
				return
			}
			defer resp.Body.Close()

			bytesRead, err := io.Copy(io.Discard, resp.Body)
			if err != nil {
				mu.Lock()
				errors++
				mu.Unlock()
				return
			}

			mu.Lock()
			totalBytes += uint64(bytesRead)
			mu.Unlock()
		}()
	}

	wg.Wait()

	if errors == connections {
		return protocol.BandwidthSample{}, fmt.Errorf("all connections failed")
	}

	duration := time.Since(start)
	durationMs := float64(duration.Microseconds()) / 1000.0
	if durationMs < 0.001 {
		durationMs = 0.001
	}
	bandwidthBps := (float64(totalBytes) * 8) / (durationMs / 1000.0)

	timestampMs := time.Since(st.testStart).Seconds() * 1000

	return protocol.BandwidthSample{
		TimestampMs:   timestampMs,
		BandwidthBps:  bandwidthBps,
		FileSizeBytes: totalBytes,
		DurationMs:    durationMs,
	}, nil
}

// measureUploadWithConnections measures upload with N parallel connections
func (st *SpeedTester) measureUploadWithConnections(size uint64, connections int) (protocol.BandwidthSample, error) {
	url := fmt.Sprintf("%s/__up", st.serverInfo.HTTPURL)

	var wg sync.WaitGroup
	var mu sync.Mutex
	errors := 0

	start := time.Now()

	// Launch parallel connections
	for i := 0; i < connections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			// Generate random data
			data := make([]byte, size)
			rand.Read(data)

			resp, err := doPost(st.client, url, bytes.NewReader(data), "application/octet-stream", st.config.AuthToken)
			if err != nil {
				mu.Lock()
				errors++
				mu.Unlock()
				return
			}
			defer resp.Body.Close()
		}()
	}

	wg.Wait()

	if errors == connections {
		return protocol.BandwidthSample{}, fmt.Errorf("all connections failed")
	}

	duration := time.Since(start)
	totalBytes := uint64(size) * uint64(connections-errors)

	durationMs := float64(duration.Microseconds()) / 1000.0
	if durationMs < 0.001 {
		durationMs = 0.001
	}
	bandwidthBps := (float64(totalBytes) * 8) / (durationMs / 1000.0)

	timestampMs := time.Since(st.testStart).Seconds() * 1000

	return protocol.BandwidthSample{
		TimestampMs:   timestampMs,
		BandwidthBps:  bandwidthBps,
		FileSizeBytes: totalBytes,
		DurationMs:    durationMs,
	}, nil
}
