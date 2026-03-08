package protocol

import "time"

// TestSize defines a test configuration for a specific file size
type TestSize struct {
	Size    uint64 `json:"size"`
	Samples int    `json:"samples"`
	Label   string `json:"label"`
}

// TestConfig defines measurement parameters
type TestConfig struct {
	// Test mode configuration
	Mode     TestMode  `json:"mode"`                // Test mode: quality, speed, application
	AppTests []AppTest `json:"app_tests,omitempty"` // Application tests to run (for application mode)

	// Bandwidth test configuration
	DownloadTests                  []TestSize    `json:"download_tests"`
	UploadTests                    []TestSize    `json:"upload_tests"`
	BandwidthFinishRequestDuration time.Duration `json:"bandwidth_finish_request_duration"`
	MinMeasurementDuration         time.Duration `json:"min_measurement_duration"`

	// Speed mode specific configuration
	ParallelConnections bool `json:"parallel_connections,omitempty"` // Use multiple parallel connections
	MaxConnections      int  `json:"max_connections,omitempty"`      // Maximum parallel connections

	// Latency test configuration
	IdleLatencyCount      int           `json:"idle_latency_count"`
	LoadedLatencyThrottle time.Duration `json:"loaded_latency_throttle"`
	LatencyTimeout        time.Duration `json:"latency_timeout"`

	// Packet loss test configuration
	PacketLossCount    uint32 `json:"packet_loss_count"`
	PacketLossDuration uint64 `json:"packet_loss_duration"` // seconds

	// Statistical percentiles
	LatencyPercentile   float64 `json:"latency_percentile"`
	BandwidthPercentile float64 `json:"bandwidth_percentile"`

	// Auth / orchestration
	AuthToken string `json:"auth_token,omitempty"` // Bearer token for authenticated requests
	TestID    string `json:"test_id,omitempty"`    // Unique test run identifier
}

// DefaultConfig returns default test configuration (quality mode)
func DefaultConfig() TestConfig {
	return TestConfig{
		Mode: ModeQuality,
		DownloadTests: []TestSize{
			{Size: 100_000, Samples: 10, Label: "100kB"},
			{Size: 1_000_000, Samples: 8, Label: "1MB"},
			{Size: 10_000_000, Samples: 6, Label: "10MB"},
			{Size: 25_000_000, Samples: 4, Label: "25MB"},
			{Size: 100_000_000, Samples: 3, Label: "100MB"},
		},
		UploadTests: []TestSize{
			{Size: 100_000, Samples: 10, Label: "100kB"},
			{Size: 1_000_000, Samples: 8, Label: "1MB"},
			{Size: 10_000_000, Samples: 6, Label: "10MB"},
			{Size: 25_000_000, Samples: 4, Label: "25MB"},
			{Size: 50_000_000, Samples: 3, Label: "50MB"},
		},
		BandwidthFinishRequestDuration: 1000 * time.Millisecond,
		MinMeasurementDuration:         10 * time.Millisecond,
		IdleLatencyCount:               20,
		LoadedLatencyThrottle:          400 * time.Millisecond,
		LatencyTimeout:                 5 * time.Second,
		PacketLossCount:                1000,
		PacketLossDuration:             10,
		LatencyPercentile:              0.5,
		BandwidthPercentile:            0.9,
		ParallelConnections:            false,
		MaxConnections:                 1,
	}
}

// ConfigForMode returns configuration for a specific test mode
func ConfigForMode(mode TestMode, appTests []AppTest) TestConfig {
	switch mode {
	case ModeSpeed:
		return SpeedModeConfig()
	case ModeApplication:
		return ApplicationModeConfig(appTests)
	default:
		return DefaultConfig() // quality mode
	}
}

// SpeedModeConfig returns configuration for speed mode (Ookla-style)
func SpeedModeConfig() TestConfig {
	return TestConfig{
		Mode: ModeSpeed,
		DownloadTests: []TestSize{
			{Size: 10_000_000, Samples: 1, Label: "10MB"},
			{Size: 25_000_000, Samples: 1, Label: "25MB"},
			{Size: 100_000_000, Samples: 1, Label: "100MB"},
			{Size: 250_000_000, Samples: 1, Label: "250MB"},
		},
		UploadTests: []TestSize{
			{Size: 10_000_000, Samples: 1, Label: "10MB"},
			{Size: 25_000_000, Samples: 1, Label: "25MB"},
			{Size: 100_000_000, Samples: 1, Label: "100MB"},
			{Size: 150_000_000, Samples: 1, Label: "150MB"},
		},
		BandwidthFinishRequestDuration: 5000 * time.Millisecond,
		MinMeasurementDuration:         10 * time.Millisecond,
		IdleLatencyCount:               10,
		LoadedLatencyThrottle:          500 * time.Millisecond,
		LatencyTimeout:                 5 * time.Second,
		PacketLossCount:                500,
		PacketLossDuration:             10,
		LatencyPercentile:              0.5,
		BandwidthPercentile:            1.0, // Maximum for speed mode
		ParallelConnections:            true,
		MaxConnections:                 8,
	}
}

// ApplicationModeConfig returns configuration for application mode
func ApplicationModeConfig(appTests []AppTest) TestConfig {
	return TestConfig{
		Mode:                           ModeApplication,
		AppTests:                       appTests,
		BandwidthFinishRequestDuration: 1000 * time.Millisecond,
		MinMeasurementDuration:         10 * time.Millisecond,
		IdleLatencyCount:               10,
		LoadedLatencyThrottle:          100 * time.Millisecond, // Higher frequency for gaming
		LatencyTimeout:                 5 * time.Second,
		PacketLossCount:                2000, // More packets for gaming test
		PacketLossDuration:             20,   // Longer duration for application tests
		LatencyPercentile:              0.99, // P99 for gaming
		BandwidthPercentile:            0.9,
		ParallelConnections:            false,
		MaxConnections:                 1,
	}
}

// ServerInfo represents a measurement server
type ServerInfo struct {
	ID                 string       `json:"id"`
	Name               string       `json:"name"`
	Country            string       `json:"country"`
	HTTPURL            string       `json:"http_url"`
	WebRTCSignalingURL string       `json:"webrtc_signaling_url"`
	STUNServers        []string     `json:"stun_servers"`
	TURNServers        []TURNServer `json:"turn_servers"`
	Enabled            bool         `json:"enabled"`
}

// TURNServer represents a TURN server configuration
type TURNServer struct {
	URLs       string `json:"urls"`
	Username   string `json:"username,omitempty"`
	Credential string `json:"credential,omitempty"`
}

// ServerRegistry holds available servers
type ServerRegistry struct {
	Servers []ServerInfo `json:"servers"`
}
