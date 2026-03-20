package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/fatih/color"
	"github.com/netprofile/qoe-go/internal/protocol"
	"github.com/netprofile/qoe-go/testplan"
)

// displayPlanResult renders a clean Ookla-style text summary from plan metrics.
func displayPlanResult(plan *testplan.TestPlan, result *testplan.PlanResult, server *protocol.ServerInfo) {
	collector := testplan.NewMetricCollector()
	for _, m := range result.Metrics {
		collector.Collect(m)
	}

	mode := plan.Tags["mode"]

	// Header
	bold := color.New(color.Bold)
	switch mode {
	case "speed":
		bold.Println("   Speedtest by netprofile")
	case "quality":
		bold.Println("   Quality Test by netprofile")
	case "video-call":
		bold.Println("   Video Call Test by netprofile")
	default:
		bold.Printf("   %s by netprofile\n", plan.Name)
	}
	fmt.Println()

	// Server line
	if server != nil {
		serverDesc := server.Name
		if server.Country != "" {
			serverDesc += " (" + server.Country + ")"
		}
		printRow("Server", serverDesc)
	}

	// Idle latency
	idleMetrics := collector.ByTag("phase", "idle-latency")
	idleLatency := filterByPrimitive(idleMetrics, "latency")
	if len(idleLatency) > 0 {
		stats := collector.Stats(idleLatency, "latency")
		jitter := computeJitter(idleLatency, "latency")
		printRow("Idle Latency", fmt.Sprintf("%8.2f ms   (jitter: %.1fms)", stats.Median, jitter))
	}

	switch mode {
	case "speed":
		displaySpeedResults(collector)
	case "quality":
		displayQualityResults(collector)
	case "video-call":
		displayVideoCallResults(collector)
	default:
		displaySpeedResults(collector)
	}

	// Packet loss
	plMetrics := filterByPrimitive(result.Metrics, "packetStream")
	if len(plMetrics) > 0 {
		// Use the last packetStream metric (the summary)
		m := plMetrics[len(plMetrics)-1]
		sent, _ := m.Data["packetsSent"].(float64)
		recv, _ := m.Data["packetsReceived"].(float64)
		loss, _ := m.Data["lossRatio"].(float64)
		rtt, _ := m.Data["avgRttMs"].(float64)
		if sent > 0 {
			lossStr := fmt.Sprintf("%.2f%% (%d/%d packets, avg RTT: %.1fms)",
				loss*100, int(recv), int(sent), rtt)
			if loss == 0 {
				lossStr = fmt.Sprintf("0.00%% (%d/%d packets, avg RTT: %.1fms)",
					int(recv), int(sent), rtt)
			}
			printRow("Packet Loss", lossStr)
		} else {
			printRow("Packet Loss", "Not measured")
		}
	} else {
		printRow("Packet Loss", "Not measured")
	}

	fmt.Println()
}

func displaySpeedResults(collector *testplan.MetricCollector) {
	// Download
	dlMetrics := filterByPrimitive(collector.ByTag("direction", "download"), "download")
	if len(dlMetrics) > 0 {
		bw := aggregateBandwidth(dlMetrics)
		totalBytes := sumBytes(dlMetrics)
		workers := countUniqueWorkers(dlMetrics)
		printRow("Download", fmt.Sprintf("%8.2f Mbps (data used: %s, %d connections)",
			bw/1e6, formatBytes(totalBytes), workers))

		// Loaded latency during download
		dlLatency := filterByPrimitive(collector.ByTag("measurement", "loaded-download"), "latency")
		if len(dlLatency) > 0 {
			stats := collector.Stats(dlLatency, "latency")
			jitter := computeJitter(dlLatency, "latency")
			printRow("", fmt.Sprintf("%8.2f ms   (jitter: %.1fms)", stats.Median, jitter))
		}
	}

	// Upload
	ulMetrics := filterByPrimitive(collector.ByTag("direction", "upload"), "upload")
	if len(ulMetrics) > 0 {
		bw := aggregateBandwidth(ulMetrics)
		totalBytes := sumBytes(ulMetrics)
		workers := countUniqueWorkers(ulMetrics)
		printRow("Upload", fmt.Sprintf("%8.2f Mbps (data used: %s, %d connections)",
			bw/1e6, formatBytes(totalBytes), workers))

		// Loaded latency during upload
		ulLatency := filterByPrimitive(collector.ByTag("measurement", "loaded-upload"), "latency")
		if len(ulLatency) > 0 {
			stats := collector.Stats(ulLatency, "latency")
			jitter := computeJitter(ulLatency, "latency")
			printRow("", fmt.Sprintf("%8.2f ms   (jitter: %.1fms)", stats.Median, jitter))
		}
	}
}

func displayQualityResults(collector *testplan.MetricCollector) {
	fmt.Println()

	// Download by size
	dlMetrics := filterByPrimitive(collector.ByTag("direction", "download"), "download")
	if len(dlMetrics) > 0 {
		printRow("", color.New(color.Bold).Sprint("Download (by size):"))
		displayQualitySizeBreakdown(collector, dlMetrics, "loaded-download")
	}

	fmt.Println()

	// Upload by size
	ulMetrics := filterByPrimitive(collector.ByTag("direction", "upload"), "upload")
	if len(ulMetrics) > 0 {
		printRow("", color.New(color.Bold).Sprint("Upload (by size):"))
		displayQualitySizeBreakdown(collector, ulMetrics, "loaded-upload")
	}

	fmt.Println()
}

func displayQualitySizeBreakdown(collector *testplan.MetricCollector, metrics []testplan.TaggedMetric, loadedLatencyMeasurement string) {
	// Group by size tag, maintaining order
	type sizeGroup struct {
		label   string
		metrics []testplan.TaggedMetric
	}

	seen := map[string]int{}
	var groups []sizeGroup

	for _, m := range metrics {
		size := m.Tags["size"]
		phase := m.Tags["phase"]
		if size == "" || phase == "warmup" {
			continue
		}
		if idx, ok := seen[size]; ok {
			groups[idx].metrics = append(groups[idx].metrics, m)
		} else {
			seen[size] = len(groups)
			groups = append(groups, sizeGroup{label: size, metrics: []testplan.TaggedMetric{m}})
		}
	}

	for _, g := range groups {
		stats := collector.Stats(g.metrics, "bandwidth")
		detail := fmt.Sprintf("%8.2f Mbps  (%d samples", stats.Median/1e6, stats.Count)

		// Check for loaded latency in same phase
		if g.metrics[0].Tags["phase"] == "loaded" {
			latMetrics := filterByPrimitive(collector.ByTag("measurement", loadedLatencyMeasurement), "latency")
			if len(latMetrics) > 0 {
				latStats := collector.Stats(latMetrics, "latency")
				detail += fmt.Sprintf(", loaded lat: %.1fms", latStats.Median)
			}
		}
		detail += ")"

		printRow(fmt.Sprintf("%8s", g.label), detail)
	}
}

func displayVideoCallResults(collector *testplan.MetricCollector) {
	fmt.Println()

	// Incoming video (download)
	incoming := filterByPrimitive(collector.ByTag("stream", "incoming-video"), "download")
	if len(incoming) > 0 {
		stats := collector.Stats(incoming, "bandwidth")
		printRow("Incoming Video", fmt.Sprintf("%8.2f Mbps (%d samples)", stats.Median/1e6, stats.Count))
	}

	// Outgoing video (upload)
	outgoing := filterByPrimitive(collector.ByTag("stream", "outgoing-video"), "upload")
	if len(outgoing) > 0 {
		stats := collector.Stats(outgoing, "bandwidth")
		printRow("Outgoing Video", fmt.Sprintf("%8.2f Mbps (%d samples)", stats.Median/1e6, stats.Count))
	}

	// Loaded latency
	loaded := filterByPrimitive(collector.ByTag("measurement", "loaded-latency"), "latency")
	if len(loaded) > 0 {
		stats := collector.Stats(loaded, "latency")
		jitter := computeJitter(loaded, "latency")
		printRow("Loaded Latency", fmt.Sprintf("%8.2f ms   (jitter: %.1fms)", stats.Median, jitter))
	}

	fmt.Println()
}

// printRow formats a label-value pair with consistent alignment.
func printRow(label, value string) {
	if label == "" {
		fmt.Printf("%16s %s\n", "", value)
	} else {
		fmt.Printf("%14s: %s\n", label, value)
	}
}

// aggregateBandwidth computes Ookla-style aggregate bandwidth from per-stream metrics.
// Groups by 1-second time windows, sums total bytes transferred across all workers in
// each window, divides by 1 second to get aggregate bps, then takes a trimmed mean.
func aggregateBandwidth(metrics []testplan.TaggedMetric) float64 {
	if len(metrics) == 0 {
		return 0
	}

	// Sum bytes transferred per 1-second time window
	windowBytes := map[int]float64{}
	for _, m := range metrics {
		if b, ok := m.Data["bytes"].(float64); ok {
			bucket := int(m.Timestamp)
			windowBytes[bucket] += b
		}
	}

	if len(windowBytes) == 0 {
		return 0
	}

	// Convert each window's total bytes to bps (bytes * 8 / 1 second)
	values := make([]float64, 0, len(windowBytes))
	for _, b := range windowBytes {
		values = append(values, b*8) // bits per 1-second window
	}
	sort.Float64s(values)

	// Trimmed mean: discard bottom 30%, top 10%
	n := len(values)
	lo := int(math.Floor(float64(n) * 0.3))
	hi := int(math.Ceil(float64(n) * 0.9))
	if lo >= hi {
		lo = 0
		hi = n
	}

	sum := 0.0
	for _, v := range values[lo:hi] {
		sum += v
	}
	return sum / float64(hi-lo)
}

// computeJitter returns the standard deviation of a data key across metrics.
func computeJitter(metrics []testplan.TaggedMetric, dataKey string) float64 {
	var values []float64
	for _, m := range metrics {
		if v, ok := m.Data[dataKey].(float64); ok {
			values = append(values, v)
		}
	}
	if len(values) < 2 {
		return 0
	}
	mean := 0.0
	for _, v := range values {
		mean += v
	}
	mean /= float64(len(values))

	variance := 0.0
	for _, v := range values {
		d := v - mean
		variance += d * d
	}
	variance /= float64(len(values))
	return math.Sqrt(variance)
}

// filterByPrimitive returns only metrics matching the given primitive type.
func filterByPrimitive(metrics []testplan.TaggedMetric, prim string) []testplan.TaggedMetric {
	var out []testplan.TaggedMetric
	for _, m := range metrics {
		if m.Primitive == prim {
			out = append(out, m)
		}
	}
	return out
}

// countUniqueWorkers counts unique worker paths from ramp step paths.
func countUniqueWorkers(metrics []testplan.TaggedMetric) int {
	workers := map[string]bool{}
	for _, m := range metrics {
		// Extract worker prefix: e.g. "[2]/ramp[3]/iter[0]" -> "[2]/ramp[3]"
		path := m.StepPath
		if idx := strings.LastIndex(path, "/iter["); idx >= 0 {
			workers[path[:idx]] = true
		} else {
			workers[path] = true
		}
	}
	return len(workers)
}

// sumBytes sums the "bytes" data field across metrics.
func sumBytes(metrics []testplan.TaggedMetric) float64 {
	total := 0.0
	for _, m := range metrics {
		if b, ok := m.Data["bytes"].(float64); ok {
			total += b
		}
	}
	return total
}

// formatBytes returns a human-readable byte count.
func formatBytes(b float64) string {
	switch {
	case b >= 1e9:
		return fmt.Sprintf("%.1f GB", b/1e9)
	case b >= 1e6:
		return fmt.Sprintf("%.1f MB", b/1e6)
	case b >= 1e3:
		return fmt.Sprintf("%.1f KB", b/1e3)
	default:
		return fmt.Sprintf("%.0f B", b)
	}
}
