package protocol

// ActivityRatings contains quality ratings for different activities
type ActivityRatings struct {
	VideoStreaming string `json:"video_streaming"`
	OnlineGaming   string `json:"online_gaming"`
	VideoChatting  string `json:"video_chatting"`
}

// TestResults contains all measurement results
type TestResults struct {
	Mode               TestMode             `json:"mode"`                          // Test mode that was run
	AppTests           []AppTest            `json:"app_tests,omitempty"`           // Application tests that were run (for application mode)
	ServerInfo         ServerInfo           `json:"server_info"`
	Download           BandwidthResult      `json:"download"`
	Upload             BandwidthResult      `json:"upload"`
	Latency            LatencyResult        `json:"latency"`
	PacketLoss         PacketLossResult     `json:"packet_loss"`
	QualityScore       float64              `json:"quality_score"`
	ActivityRatings    ActivityRatings      `json:"activity_ratings"`
	ApplicationResults *ApplicationResults  `json:"application_results,omitempty"` // Application mode results
}

// TestSizeResult contains results for a specific test size
type TestSizeResult struct {
	Size       uint64            `json:"size"`
	Label      string            `json:"label"`
	Samples    []BandwidthSample `json:"samples"`
	Statistics Statistics        `json:"statistics"`
}

// BandwidthResult contains bandwidth measurement data
type BandwidthResult struct {
	BandwidthBps  float64           `json:"bandwidth_bps"`
	BandwidthMbps float64           `json:"bandwidth_mbps"`
	Statistics    Statistics        `json:"statistics"`
	Samples       []BandwidthSample `json:"samples"`
	TestsBySize   []TestSizeResult  `json:"tests_by_size"`
	Direction     Direction         `json:"direction"`
}

// BandwidthSample represents a single bandwidth measurement
type BandwidthSample struct {
	TimestampMs   float64 `json:"timestamp_ms"`
	BandwidthBps  float64 `json:"bandwidth_bps"`
	FileSizeBytes uint64  `json:"file_size_bytes"`
	DurationMs    float64 `json:"duration_ms"`
}

// LatencyResult contains latency measurement data
type LatencyResult struct {
	IdleLatencyMs        float64         `json:"idle_latency_ms"`
	LoadedLatencyMs      float64         `json:"loaded_latency_ms"`
	JitterMs             float64         `json:"jitter_ms"`
	BufferbloatMs        float64         `json:"bufferbloat_ms"`
	IdleStats            Statistics      `json:"idle_stats"`
	LoadedStats          Statistics      `json:"loaded_stats"`
	DownloadLatencyStats Statistics      `json:"download_latency_stats"`
	UploadLatencyStats   Statistics      `json:"upload_latency_stats"`
	IdleSamples          []LatencySample `json:"idle_samples"`
	LoadedSamples        []LatencySample `json:"loaded_samples"`
	DownloadSamples      []LatencySample `json:"download_latency_samples"`
	UploadSamples        []LatencySample `json:"upload_latency_samples"`
}

// LatencySample represents a single latency measurement
type LatencySample struct {
	TimestampMs float64 `json:"timestamp_ms"`
	LatencyMs   float64 `json:"latency_ms"`
}

// PacketLossResult contains packet loss measurement data
type PacketLossResult struct {
	PacketsSent     uint32         `json:"packets_sent"`
	PacketsReceived uint32         `json:"packets_received"`
	LossRatio       float64        `json:"loss_ratio"`
	AverageRTTMs    float64        `json:"average_rtt_ms"`
	Packets         []PacketSample `json:"packets"`
}

// PacketSample represents a single packet measurement
type PacketSample struct {
	Sequence            uint32   `json:"sequence"`
	SentTimestampUs     uint64   `json:"sent_timestamp_us"`
	ReceivedTimestampUs *uint64  `json:"received_timestamp_us,omitempty"`
	RTTMs               *float64 `json:"rtt_ms,omitempty"`
}

// Statistics contains statistical analysis
type Statistics struct {
	Min     float64   `json:"min"`
	Max     float64   `json:"max"`
	Mean    float64   `json:"mean"`
	Median  float64   `json:"median"`
	P10     float64   `json:"p10"`
	P25     float64   `json:"p25"`
	P50     float64   `json:"p50"`
	P75     float64   `json:"p75"`
	P90     float64   `json:"p90"`
	StdDev  float64   `json:"std_dev"`
	Samples []float64 `json:"samples"`
}

// ApplicationResults contains results from application mode tests
type ApplicationResults struct {
	StreamingResult  *StreamingResult  `json:"streaming,omitempty"`  // Only if streaming test ran
	GamingResult     *GamingResult     `json:"gaming,omitempty"`     // Only if gaming test ran
	ConferenceResult *ConferenceResult `json:"conference,omitempty"` // Only if conference test ran
}

// StreamingResult contains video streaming test results
type StreamingResult struct {
	MaxSustainedBitrateMbps float64 `json:"max_sustained_bitrate_mbps"` // Highest stable bitrate achieved
	StartupLatencyMs        float64 `json:"startup_latency_ms"`         // Time to first byte
	RebufferEvents          int     `json:"rebuffer_events"`            // Count of buffering events
	BufferHealthPercent     float64 `json:"buffer_health_percent"`      // Percentage of time buffer was healthy
	QualityPrediction       string  `json:"quality_prediction"`         // "4K", "1080p", "720p", "480p"
}

// GamingResult contains competitive gaming test results
type GamingResult struct {
	LatencyMinMs       float64 `json:"latency_min_ms"`        // Minimum latency
	LatencyP50Ms       float64 `json:"latency_p50_ms"`        // Median latency
	LatencyP95Ms       float64 `json:"latency_p95_ms"`        // 95th percentile latency
	LatencyP99Ms       float64 `json:"latency_p99_ms"`        // 99th percentile latency (critical)
	LatencyMaxMs       float64 `json:"latency_max_ms"`        // Maximum latency
	JitterStdDevMs     float64 `json:"jitter_stddev_ms"`      // Jitter standard deviation
	JitterSpikesCount  int     `json:"jitter_spikes_count"`   // Count of jitter spikes (>20ms variation)
	PacketLossBursts   int     `json:"packet_loss_bursts"`    // Count of packet loss burst patterns
	GamingScore        string  `json:"gaming_score"`          // "Good", "Fair", "Poor"
}

// ConferenceResult contains video conferencing test results
type ConferenceResult struct {
	UploadSustainedMbps      float64 `json:"upload_sustained_mbps"`      // Sustained upload bandwidth
	DownloadSustainedMbps    float64 `json:"download_sustained_mbps"`    // Sustained download bandwidth
	BidirectionalLatencyMs   float64 `json:"bidirectional_latency_ms"`   // Latency during bidirectional load
	SymmetryRatio            float64 `json:"symmetry_ratio"`             // Upload/download balance (0-1)
	ConferenceScore          string  `json:"conference_score"`           // "Good", "Fair", "Poor"
}
