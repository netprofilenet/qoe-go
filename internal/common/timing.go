package common

import "time"

// CurrentTimestampUs returns the current timestamp in microseconds
func CurrentTimestampUs() uint64 {
	return uint64(time.Now().UnixMicro())
}

// CurrentTimestampMs returns the current timestamp in milliseconds
func CurrentTimestampMs() float64 {
	return float64(time.Now().UnixMilli())
}

// DurationToMs converts a duration to milliseconds
func DurationToMs(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}
