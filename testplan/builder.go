package testplan

import "time"

// PlanBuilder builds a TestPlan with a fluent API.
type PlanBuilder struct {
	name  string
	tags  map[string]string
	steps []StepNode
}

// New creates a new PlanBuilder.
func New(name string) *PlanBuilder {
	return &PlanBuilder{
		name: name,
		tags: make(map[string]string),
	}
}

// Tag adds a tag to the plan.
func (b *PlanBuilder) Tag(key, value string) *PlanBuilder {
	b.tags[key] = value
	return b
}

// Download adds a download step.
func (b *PlanBuilder) Download(bytes int64) *PlanBuilder {
	b.steps = append(b.steps, DownloadStep(bytes))
	return b
}

// Upload adds an upload step.
func (b *PlanBuilder) Upload(bytes int64) *PlanBuilder {
	b.steps = append(b.steps, UploadStep(bytes))
	return b
}

// Latency adds a latency step.
func (b *PlanBuilder) Latency() *PlanBuilder {
	b.steps = append(b.steps, LatencyStep())
	return b
}

// Connect adds a WebRTC connect step.
func (b *PlanBuilder) Connect(id string) *PlanBuilder {
	b.steps = append(b.steps, ConnectStep(id))
	return b
}

// Repeat adds a repeat-by-count step.
func (b *PlanBuilder) Repeat(count int, interval time.Duration, step StepNode) *PlanBuilder {
	b.steps = append(b.steps, StepNode{
		Repeat: &RepeatStep{
			Count:    count,
			Interval: interval,
			Step:     step,
		},
	})
	return b
}

// RepeatFor adds a repeat-by-duration step.
func (b *PlanBuilder) RepeatFor(duration time.Duration, interval time.Duration, step StepNode) *PlanBuilder {
	b.steps = append(b.steps, StepNode{
		Repeat: &RepeatStep{
			Duration: duration,
			Interval: interval,
			Step:     step,
		},
	})
	return b
}

// Parallel adds a parallel group step.
func (b *PlanBuilder) Parallel(concurrency int, steps ...StepNode) *PlanBuilder {
	b.steps = append(b.steps, StepNode{
		Group: &GroupStep{
			Mode:        "parallel",
			Concurrency: concurrency,
			Steps:       steps,
		},
	})
	return b
}

// Sequential adds a sequential group step.
func (b *PlanBuilder) Sequential(steps ...StepNode) *PlanBuilder {
	b.steps = append(b.steps, StepNode{
		Group: &GroupStep{
			Mode:  "sequential",
			Steps: steps,
		},
	})
	return b
}

// Build returns the final TestPlan.
func (b *PlanBuilder) Build() *TestPlan {
	return &TestPlan{
		Version: 2,
		Name:    b.name,
		Tags:    b.tags,
		Steps:   b.steps,
	}
}

// DownloadStep creates a download StepNode.
func DownloadStep(bytes int64) StepNode {
	return StepNode{
		Primitive: &PrimitiveStep{
			Type:  StepDownload,
			Bytes: bytes,
		},
	}
}

// UploadStep creates an upload StepNode.
func UploadStep(bytes int64) StepNode {
	return StepNode{
		Primitive: &PrimitiveStep{
			Type:  StepUpload,
			Bytes: bytes,
		},
	}
}

// LatencyStep creates a latency StepNode.
func LatencyStep() StepNode {
	return StepNode{
		Primitive: &PrimitiveStep{
			Type: StepLatency,
		},
	}
}

// ConnectStep creates a WebRTC connect StepNode.
func ConnectStep(id string) StepNode {
	return StepNode{
		Primitive: &PrimitiveStep{
			Type: StepConnect,
			ID:   id,
		},
	}
}

// PacketStreamStep creates a packet stream StepNode.
func PacketStreamStep(connectionRef string, count int, interval time.Duration, packetSize int) StepNode {
	return StepNode{
		Primitive: &PrimitiveStep{
			Type:          StepPacketStream,
			ConnectionRef: connectionRef,
			Count:         count,
			Interval:      interval,
			PacketSize:    packetSize,
		},
	}
}
