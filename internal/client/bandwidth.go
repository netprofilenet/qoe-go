package client

import (
	"crypto/rand"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/netprofile/qoe-go/internal/common"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// BandwidthTester measures bandwidth
type BandwidthTester struct {
	serverInfo *protocol.ServerInfo
	config     *protocol.TestConfig
	client     *http.Client
	testStart  time.Time
}

// NewBandwidthTester creates a new bandwidth tester
func NewBandwidthTester(server *protocol.ServerInfo, config *protocol.TestConfig) *BandwidthTester {
	return &BandwidthTester{
		serverInfo: server,
		config:     config,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		testStart: time.Now(),
	}
}

// MeasureDownload measures download bandwidth
func (bt *BandwidthTester) MeasureDownload() (*protocol.BandwidthResult, error) {
	var allSamples []protocol.BandwidthSample
	var bandwidths []float64
	var testsBySize []protocol.TestSizeResult

	for _, testConfig := range bt.config.DownloadTests {
		var sizeSamples []protocol.BandwidthSample
		var sizeBandwidths []float64

		for i := 0; i < testConfig.Samples; i++ {
			sample, err := bt.measureDownloadSize(testConfig.Size)
			if err != nil {
				continue
			}

			sizeSamples = append(sizeSamples, sample)
			sizeBandwidths = append(sizeBandwidths, sample.BandwidthBps)
			allSamples = append(allSamples, sample)
			bandwidths = append(bandwidths, sample.BandwidthBps)

			// Stop if duration >= threshold
			if sample.DurationMs >= float64(bt.config.BandwidthFinishRequestDuration.Milliseconds()) {
				// Store partial results for this size
				if len(sizeSamples) > 0 {
					testsBySize = append(testsBySize, protocol.TestSizeResult{
						Size:       testConfig.Size,
						Label:      testConfig.Label,
						Samples:    sizeSamples,
						Statistics: common.CalculateStatistics(sizeBandwidths),
					})
				}
				goto done
			}
		}

		// Store complete results for this size
		if len(sizeSamples) > 0 {
			testsBySize = append(testsBySize, protocol.TestSizeResult{
				Size:       testConfig.Size,
				Label:      testConfig.Label,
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
	bandwidth := stats.P90

	return &protocol.BandwidthResult{
		BandwidthBps:  bandwidth,
		BandwidthMbps: bandwidth / 1_000_000,
		Statistics:    stats,
		Samples:       allSamples,
		TestsBySize:   testsBySize,
		Direction:     protocol.DirectionDownload,
	}, nil
}

func (bt *BandwidthTester) measureDownloadSize(size uint64) (protocol.BandwidthSample, error) {
	url := fmt.Sprintf("%s/__down?bytes=%d", bt.serverInfo.HTTPURL, size)

	start := time.Now()
	resp, err := doGet(bt.client, url, bt.config.AuthToken)
	if err != nil {
		return protocol.BandwidthSample{}, err
	}
	defer resp.Body.Close()

	// Read all data
	bytesRead, err := io.Copy(io.Discard, resp.Body)
	if err != nil {
		return protocol.BandwidthSample{}, err
	}

	duration := time.Since(start)

	// Get server processing time
	serverTimingStr := resp.Header.Get("X-Server-Timing")
	serverTiming, _ := strconv.ParseUint(serverTimingStr, 10, 64)

	// Adjust duration
	adjustedDuration := duration - time.Duration(serverTiming)*time.Microsecond
	if adjustedDuration < 1*time.Millisecond {
		adjustedDuration = 1 * time.Millisecond
	}

	durationMs := float64(adjustedDuration.Microseconds()) / 1000.0
	if durationMs < 0.001 {
		durationMs = 0.001 // Minimum 1 microsecond
	}
	bandwidthBps := (float64(bytesRead) * 8) / (durationMs / 1000.0)

	timestampMs := time.Since(bt.testStart).Seconds() * 1000

	return protocol.BandwidthSample{
		TimestampMs:   timestampMs,
		BandwidthBps:  bandwidthBps,
		FileSizeBytes: uint64(bytesRead),
		DurationMs:    durationMs,
	}, nil
}

// MeasureUpload measures upload bandwidth
func (bt *BandwidthTester) MeasureUpload() (*protocol.BandwidthResult, error) {
	var allSamples []protocol.BandwidthSample
	var bandwidths []float64
	var testsBySize []protocol.TestSizeResult

	for _, testConfig := range bt.config.UploadTests {
		var sizeSamples []protocol.BandwidthSample
		var sizeBandwidths []float64

		for i := 0; i < testConfig.Samples; i++ {
			sample, err := bt.measureUploadSize(testConfig.Size)
			if err != nil {
				continue
			}

			sizeSamples = append(sizeSamples, sample)
			sizeBandwidths = append(sizeBandwidths, sample.BandwidthBps)
			allSamples = append(allSamples, sample)
			bandwidths = append(bandwidths, sample.BandwidthBps)

			if sample.DurationMs >= float64(bt.config.BandwidthFinishRequestDuration.Milliseconds()) {
				// Store partial results for this size
				if len(sizeSamples) > 0 {
					testsBySize = append(testsBySize, protocol.TestSizeResult{
						Size:       testConfig.Size,
						Label:      testConfig.Label,
						Samples:    sizeSamples,
						Statistics: common.CalculateStatistics(sizeBandwidths),
					})
				}
				goto done
			}
		}

		// Store complete results for this size
		if len(sizeSamples) > 0 {
			testsBySize = append(testsBySize, protocol.TestSizeResult{
				Size:       testConfig.Size,
				Label:      testConfig.Label,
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
	bandwidth := stats.P90

	return &protocol.BandwidthResult{
		BandwidthBps:  bandwidth,
		BandwidthMbps: bandwidth / 1_000_000,
		Statistics:    stats,
		Samples:       allSamples,
		TestsBySize:   testsBySize,
		Direction:     protocol.DirectionUpload,
	}, nil
}

func (bt *BandwidthTester) measureUploadSize(size uint64) (protocol.BandwidthSample, error) {
	// Generate random data
	data := make([]byte, size)
	rand.Read(data)

	url := fmt.Sprintf("%s/__up", bt.serverInfo.HTTPURL)

	start := time.Now()
	resp, err := doPost(bt.client, url, bytes.NewReader(data), "application/octet-stream", bt.config.AuthToken)
	if err != nil {
		return protocol.BandwidthSample{}, err
	}
	defer resp.Body.Close()

	duration := time.Since(start)
	durationMs := float64(duration.Microseconds()) / 1000.0
	if durationMs < 0.001 {
		durationMs = 0.001 // Minimum 1 microsecond
	}
	bandwidthBps := (float64(size) * 8) / (durationMs / 1000.0)

	timestampMs := time.Since(bt.testStart).Seconds() * 1000

	return protocol.BandwidthSample{
		TimestampMs:   timestampMs,
		BandwidthBps:  bandwidthBps,
		FileSizeBytes: size,
		DurationMs:    durationMs,
	}, nil
}
