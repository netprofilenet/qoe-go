package protocol

import "fmt"

// TestMode represents the type of network test to run
type TestMode string

// AppTest represents a specific application test in application mode
type AppTest string

const (
	// ModeQuality represents Cloudflare-style real-world performance testing
	ModeQuality TestMode = "quality"
	// ModeSpeed represents Ookla-style peak bandwidth measurement
	ModeSpeed TestMode = "speed"
	// ModeApplication represents application-specific testing
	ModeApplication TestMode = "application"
)

const (
	// AppStreaming represents video streaming test (Netflix/YouTube)
	AppStreaming AppTest = "streaming"
	// AppGaming represents competitive gaming performance test
	AppGaming AppTest = "gaming"
	// AppConference represents video conferencing test (Zoom/Teams)
	AppConference AppTest = "conference"
)

// Validate checks if the TestMode is valid
func (m TestMode) Validate() error {
	switch m {
	case ModeQuality, ModeSpeed, ModeApplication:
		return nil
	default:
		return fmt.Errorf("invalid mode: %s (must be: quality, speed, application)", m)
	}
}

// Validate checks if the AppTest is valid
func (a AppTest) Validate() error {
	switch a {
	case AppStreaming, AppGaming, AppConference:
		return nil
	default:
		return fmt.Errorf("invalid app test: %s (must be: streaming, gaming, conference)", a)
	}
}

// Description returns a human-readable description of the TestMode
func (m TestMode) Description() string {
	switch m {
	case ModeQuality:
		return "Real-World Performance (Cloudflare-style)"
	case ModeSpeed:
		return "Maximum Bandwidth (Ookla-style)"
	case ModeApplication:
		return "Application-Specific Testing"
	default:
		return "Unknown"
	}
}

// Description returns a human-readable description of the AppTest
func (a AppTest) Description() string {
	switch a {
	case AppStreaming:
		return "Video Streaming (Netflix/YouTube)"
	case AppGaming:
		return "Competitive Gaming"
	case AppConference:
		return "Video Conferencing (Zoom/Teams)"
	default:
		return "Unknown"
	}
}
