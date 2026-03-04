package qoe

// ServerInfo identifies a measurement server.
type ServerInfo struct {
	ID                 string
	Name               string
	Country            string
	HTTPURL            string
	WebRTCSignalingURL string
	STUNServers        []string
}

// AppTest selects an application-specific test.
type AppTest string

const (
	Streaming  AppTest = "streaming"
	Gaming     AppTest = "gaming"
	Conference AppTest = "conference"
)

// BandwidthResult contains bandwidth measurement results.
type BandwidthResult struct {
	BandwidthBps  float64
	BandwidthMbps float64
}

// LatencyResult contains latency measurement results.
type LatencyResult struct {
	IdleLatencyMs   float64
	LoadedLatencyMs float64
	JitterMs        float64
	BufferbloatMs   float64
}

// PacketLossResult contains packet loss measurement results.
type PacketLossResult struct {
	PacketsSent     uint32
	PacketsReceived uint32
	LossRatio       float64
	AverageRTTMs    float64
}

// ActivityRatings rates connection quality for common activities.
type ActivityRatings struct {
	VideoStreaming string // "Good", "Fair", "Poor"
	OnlineGaming   string
	VideoChatting  string
}

// QualityResults holds results from RunQualityTest.
type QualityResults struct {
	Download        BandwidthResult
	Upload          BandwidthResult
	Latency         LatencyResult
	PacketLoss      PacketLossResult
	QualityScore    float64
	ActivityRatings ActivityRatings
}

// SpeedResults holds results from RunSpeedTest.
type SpeedResults struct {
	Download   BandwidthResult
	Upload     BandwidthResult
	Latency    LatencyResult
	PacketLoss PacketLossResult
}

// ApplicationResults holds results from RunApplicationTest.
type ApplicationResults struct {
	Streaming  *StreamingResult
	Gaming     *GamingResult
	Conference *ConferenceResult
}

// StreamingResult holds video streaming test results.
type StreamingResult struct {
	MaxSustainedBitrateMbps float64
	StartupLatencyMs        float64
	RebufferEvents          int
	BufferHealthPercent     float64
	QualityPrediction       string // "4K", "1080p", "720p", "480p"
}

// GamingResult holds competitive gaming test results.
type GamingResult struct {
	LatencyP50Ms   float64
	LatencyP99Ms   float64
	JitterStdDevMs float64
	GamingScore    string // "Good", "Fair", "Poor"
}

// ConferenceResult holds video conferencing test results.
type ConferenceResult struct {
	UploadSustainedMbps    float64
	DownloadSustainedMbps  float64
	BidirectionalLatencyMs float64
	SymmetryRatio          float64
	ConferenceScore        string // "Good", "Fair", "Poor"
}

// ProgressEvent is emitted during test execution.
type ProgressEvent struct {
	Phase   string  // "download", "upload", "latency", "packet-loss"
	Percent float64 // 0-100
	Message string
}

// SampleEvent is emitted when a new measurement sample is available.
type SampleEvent struct {
	Phase       string
	TimestampMs float64
	Value       float64
	Unit        string // "bps", "ms", etc.
}
