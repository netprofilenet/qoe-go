package testplan

import "time"

// StepType discriminates step nodes.
type StepType string

const (
	StepDownload     StepType = "download"
	StepUpload       StepType = "upload"
	StepLatency      StepType = "latency"
	StepConnect      StepType = "connect"
	StepPacketStream StepType = "packetStream"
	StepWSConnect    StepType = "wsConnect"
	StepGroup        StepType = "group"
	StepRepeat       StepType = "repeat"
)

// StepNode is a node in the plan tree. Exactly one of Primitive/Group/Repeat is non-nil.
type StepNode struct {
	Primitive *PrimitiveStep
	Group     *GroupStep
	Repeat    *RepeatStep
}

// PrimitiveStep represents a leaf test operation.
type PrimitiveStep struct {
	Type          StepType
	Bytes         int64             // download/upload size
	Duration      time.Duration     // download/upload/packetStream duration (0 = not set)
	Transport     string            // download/upload: "http" (default) or "ws"
	Method        string            // latency: "http" or "webrtc"
	ConnectionRef string            // ref to connect/wsConnect step ID
	ID            string            // connect/wsConnect: unique ID
	Count         int               // packetStream: packet count
	Interval      time.Duration     // packetStream: interval
	PacketSize    int               // packetStream: bytes per packet
	Direction     string            // packetStream: "send" or "echo"
	Tags          map[string]string
}

// RampConfig configures adaptive worker ramp-up for parallel groups.
type RampConfig struct {
	Min              int           // starting number of workers
	Max              int           // maximum number of workers
	Interval         time.Duration // how often to check throughput
	PlateauThreshold float64       // fractional gain below which ramp stops (default 0.05)
}

// GroupStep runs children sequentially or in parallel.
type GroupStep struct {
	Mode        string      // "sequential" or "parallel"
	Concurrency int         // parallel only (0 = unlimited)
	Workers     int         // parallel only: replicate Steps[0] N times (0 = disabled)
	Ramp        *RampConfig // parallel only: adaptive worker ramp-up (nil = disabled)
	DependsOn   []string
	Steps       []StepNode
	Tags        map[string]string
}

// RepeatStep loops a child step by count or duration.
type RepeatStep struct {
	Count    int           // 0 = use Duration
	Duration time.Duration // 0 = use Count
	Interval time.Duration
	Step     StepNode
	Tags     map[string]string
}

// TestPlan is the top-level plan.
type TestPlan struct {
	Version int
	Name    string
	Tags    map[string]string
	Steps   []StepNode
}

// TaggedMetric emitted during plan execution.
type TaggedMetric struct {
	Timestamp float64
	Primitive string
	StepPath  string
	Tags      map[string]string
	Data      map[string]interface{}
}

// PlanResult is the final result of running a plan.
type PlanResult struct {
	Success  bool
	Duration time.Duration
	Metrics  []TaggedMetric
	Error    error
}
