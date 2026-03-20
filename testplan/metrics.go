package testplan

import (
	"math"
	"sort"
	"sync"
)

// Statistics holds descriptive statistics for a set of values.
type Statistics struct {
	Min    float64
	Max    float64
	Mean   float64
	Median float64
	P90    float64
	P99    float64
	Count  int
}

// MetricCollector collects tagged metrics with thread-safe access and subscriptions.
type MetricCollector struct {
	mu      sync.RWMutex
	metrics []TaggedMetric
	subs    []func(TaggedMetric)
}

// NewMetricCollector creates a new MetricCollector.
func NewMetricCollector() *MetricCollector {
	return &MetricCollector{}
}

// Collect adds a metric and notifies subscribers.
func (mc *MetricCollector) Collect(m TaggedMetric) {
	mc.mu.Lock()
	mc.metrics = append(mc.metrics, m)
	subs := make([]func(TaggedMetric), len(mc.subs))
	copy(subs, mc.subs)
	mc.mu.Unlock()

	for _, fn := range subs {
		fn(m)
	}
}

// Subscribe registers a callback for new metrics.
func (mc *MetricCollector) Subscribe(fn func(TaggedMetric)) {
	mc.mu.Lock()
	mc.subs = append(mc.subs, fn)
	mc.mu.Unlock()
}

// All returns a copy of all collected metrics.
func (mc *MetricCollector) All() []TaggedMetric {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	out := make([]TaggedMetric, len(mc.metrics))
	copy(out, mc.metrics)
	return out
}

// ByTag returns metrics matching a specific tag key-value pair.
func (mc *MetricCollector) ByTag(key, value string) []TaggedMetric {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	var out []TaggedMetric
	for _, m := range mc.metrics {
		if m.Tags[key] == value {
			out = append(out, m)
		}
	}
	return out
}

// ByPrimitive returns metrics matching a specific primitive type.
func (mc *MetricCollector) ByPrimitive(prim string) []TaggedMetric {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	var out []TaggedMetric
	for _, m := range mc.metrics {
		if m.Primitive == prim {
			out = append(out, m)
		}
	}
	return out
}

// GroupBy groups metrics by a tag key.
func (mc *MetricCollector) GroupBy(tagKey string) map[string][]TaggedMetric {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	groups := make(map[string][]TaggedMetric)
	for _, m := range mc.metrics {
		if v, ok := m.Tags[tagKey]; ok {
			groups[v] = append(groups[v], m)
		}
	}
	return groups
}

// Stats computes descriptive statistics for a data key across the given metrics.
func (mc *MetricCollector) Stats(metrics []TaggedMetric, dataKey string) *Statistics {
	var values []float64
	for _, m := range metrics {
		if v, ok := m.Data[dataKey]; ok {
			switch n := v.(type) {
			case float64:
				values = append(values, n)
			case int:
				values = append(values, float64(n))
			case int64:
				values = append(values, float64(n))
			}
		}
	}
	if len(values) == 0 {
		return &Statistics{}
	}
	return computeStats(values)
}

func computeStats(values []float64) *Statistics {
	n := len(values)
	if n == 0 {
		return &Statistics{}
	}

	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)

	sum := 0.0
	for _, v := range sorted {
		sum += v
	}

	return &Statistics{
		Min:    sorted[0],
		Max:    sorted[n-1],
		Mean:   sum / float64(n),
		Median: percentile(sorted, 0.5),
		P90:    percentile(sorted, 0.90),
		P99:    percentile(sorted, 0.99),
		Count:  n,
	}
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	rank := p * float64(n-1)
	lower := int(math.Floor(rank))
	upper := lower + 1
	if upper >= n {
		return sorted[n-1]
	}
	frac := rank - float64(lower)
	return sorted[lower]*(1-frac) + sorted[upper]*frac
}
