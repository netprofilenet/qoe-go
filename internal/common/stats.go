package common

import (
	"math"
	"sort"

	"github.com/montanaflynn/stats"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// CalculateStatistics computes statistical measures
func CalculateStatistics(samples []float64) protocol.Statistics {
	if len(samples) == 0 {
		return protocol.Statistics{}
	}

	sorted := make([]float64, len(samples))
	copy(sorted, samples)
	sort.Float64s(sorted)

	min := sorted[0]
	max := sorted[len(sorted)-1]

	mean, _ := stats.Mean(sorted)
	median, _ := stats.Median(sorted)
	p10, _ := stats.Percentile(sorted, 10)
	p25, _ := stats.Percentile(sorted, 25)
	p75, _ := stats.Percentile(sorted, 75)
	p90, _ := stats.Percentile(sorted, 90)
	stdDev, _ := stats.StandardDeviation(sorted)

	return protocol.Statistics{
		Min:     min,
		Max:     max,
		Mean:    mean,
		Median:  median,
		P10:     p10,
		P25:     p25,
		P50:     median,
		P75:     p75,
		P90:     p90,
		StdDev:  stdDev,
		Samples: sorted,
	}
}

// CalculateJitter computes average jitter
func CalculateJitter(rtts []float64) float64 {
	if len(rtts) < 2 {
		return 0
	}

	sum := 0.0
	for i := 1; i < len(rtts); i++ {
		sum += math.Abs(rtts[i] - rtts[i-1])
	}

	return sum / float64(len(rtts)-1)
}
