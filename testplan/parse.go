package testplan

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ParseDuration parses "15s", "100ms", "2m" into time.Duration.
func ParseDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	// Try standard Go duration parsing first
	d, err := time.ParseDuration(s)
	if err == nil {
		return d, nil
	}
	// Fallback: try plain number as milliseconds
	ms, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q", s)
	}
	return time.Duration(ms * float64(time.Millisecond)), nil
}

// rawRamp is the JSON representation of adaptive ramp config.
type rawRamp struct {
	Min              int     `json:"min"`
	Max              int     `json:"max"`
	Interval         string  `json:"interval"`
	PlateauThreshold float64 `json:"plateauThreshold,omitempty"`
}

// rawStep is the JSON intermediate representation for parsing.
type rawStep struct {
	Type          StepType           `json:"type"`
	Bytes         int64              `json:"bytes,omitempty"`
	Duration      string             `json:"duration,omitempty"`
	Transport     string             `json:"transport,omitempty"`
	Method        string             `json:"method,omitempty"`
	ConnectionRef string             `json:"connectionRef,omitempty"`
	ID            string             `json:"id,omitempty"`
	Count         int                `json:"count,omitempty"`
	Interval      string             `json:"interval,omitempty"`
	PacketSize    int                `json:"packetSize,omitempty"`
	Direction     string             `json:"direction,omitempty"`
	Tags          map[string]string  `json:"tags,omitempty"`
	Mode          string             `json:"mode,omitempty"`
	Concurrency   int                `json:"concurrency,omitempty"`
	Workers       int                `json:"workers,omitempty"`
	Ramp          *rawRamp           `json:"ramp,omitempty"`
	DependsOn     []string           `json:"dependsOn,omitempty"`
	Steps         []json.RawMessage  `json:"steps,omitempty"`
	Step          *json.RawMessage   `json:"step,omitempty"`
}

type rawPlan struct {
	Version int               `json:"version"`
	Name    string            `json:"name"`
	Tags    map[string]string `json:"tags,omitempty"`
	Steps   []json.RawMessage `json:"steps"`
}

// ParsePlan parses JSON bytes into a TestPlan.
func ParsePlan(data []byte) (*TestPlan, error) {
	var raw rawPlan
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse plan: %w", err)
	}

	if raw.Version != 2 {
		return nil, fmt.Errorf("unsupported plan version: %d (expected 2)", raw.Version)
	}

	steps, err := parseSteps(raw.Steps)
	if err != nil {
		return nil, err
	}

	return &TestPlan{
		Version: raw.Version,
		Name:    raw.Name,
		Tags:    raw.Tags,
		Steps:   steps,
	}, nil
}

// LoadFile reads and parses a plan from a JSON file.
func LoadFile(path string) (*TestPlan, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load plan file: %w", err)
	}
	return ParsePlan(data)
}

func parseSteps(rawSteps []json.RawMessage) ([]StepNode, error) {
	steps := make([]StepNode, 0, len(rawSteps))
	for i, raw := range rawSteps {
		node, err := parseStepNode(raw)
		if err != nil {
			return nil, fmt.Errorf("step[%d]: %w", i, err)
		}
		steps = append(steps, node)
	}
	return steps, nil
}

func parseStepNode(data json.RawMessage) (StepNode, error) {
	var raw rawStep
	if err := json.Unmarshal(data, &raw); err != nil {
		return StepNode{}, fmt.Errorf("parse step: %w", err)
	}

	switch raw.Type {
	case StepGroup:
		return parseGroupStep(raw)
	case StepRepeat:
		return parseRepeatStep(raw)
	case StepDownload, StepUpload, StepLatency, StepConnect, StepWSConnect, StepPacketStream:
		return parsePrimitiveStep(raw)
	default:
		return StepNode{}, fmt.Errorf("unknown step type: %q", raw.Type)
	}
}

func parsePrimitiveStep(raw rawStep) (StepNode, error) {
	dur, err := ParseDuration(raw.Duration)
	if err != nil {
		return StepNode{}, fmt.Errorf("primitive %q duration: %w", raw.Type, err)
	}
	interval, err := ParseDuration(raw.Interval)
	if err != nil {
		return StepNode{}, fmt.Errorf("primitive %q interval: %w", raw.Type, err)
	}

	// Validate required fields
	switch raw.Type {
	case StepDownload, StepUpload:
		if raw.Bytes == 0 && dur == 0 {
			return StepNode{}, fmt.Errorf("%s step requires bytes or duration", raw.Type)
		}
	case StepConnect:
		if raw.ID == "" {
			return StepNode{}, fmt.Errorf("connect step requires id")
		}
	case StepPacketStream:
		if raw.ConnectionRef == "" {
			return StepNode{}, fmt.Errorf("packetStream step requires connectionRef")
		}
	}

	return StepNode{
		Primitive: &PrimitiveStep{
			Type:          raw.Type,
			Bytes:         raw.Bytes,
			Duration:      dur,
			Transport:     raw.Transport,
			Method:        raw.Method,
			ConnectionRef: raw.ConnectionRef,
			ID:            raw.ID,
			Count:         raw.Count,
			Interval:      interval,
			PacketSize:    raw.PacketSize,
			Direction:     raw.Direction,
			Tags:          raw.Tags,
		},
	}, nil
}

func parseGroupStep(raw rawStep) (StepNode, error) {
	mode := strings.ToLower(raw.Mode)
	if mode == "" {
		mode = "sequential"
	}
	if mode != "sequential" && mode != "parallel" {
		return StepNode{}, fmt.Errorf("group: invalid mode %q", mode)
	}

	children, err := parseSteps(raw.Steps)
	if err != nil {
		return StepNode{}, fmt.Errorf("group steps: %w", err)
	}

	// Expand workers at parse time: replicate children[0] N times
	steps := children
	if raw.Workers > 1 && len(children) >= 1 {
		expanded := make([]StepNode, 0, raw.Workers+len(children)-1)
		for i := 0; i < raw.Workers; i++ {
			expanded = append(expanded, children[0])
		}
		expanded = append(expanded, children[1:]...)
		steps = expanded
	}

	// Parse ramp config
	var ramp *RampConfig
	if raw.Ramp != nil {
		interval, err := ParseDuration(raw.Ramp.Interval)
		if err != nil {
			return StepNode{}, fmt.Errorf("ramp interval: %w", err)
		}
		pt := raw.Ramp.PlateauThreshold
		if pt == 0 {
			pt = 0.05
		}
		ramp = &RampConfig{
			Min:              raw.Ramp.Min,
			Max:              raw.Ramp.Max,
			Interval:         interval,
			PlateauThreshold: pt,
		}
	}

	return StepNode{
		Group: &GroupStep{
			Mode:        mode,
			Concurrency: raw.Concurrency,
			Workers:     raw.Workers,
			Ramp:        ramp,
			DependsOn:   raw.DependsOn,
			Steps:       steps,
			Tags:        raw.Tags,
		},
	}, nil
}

func parseRepeatStep(raw rawStep) (StepNode, error) {
	dur, err := ParseDuration(raw.Duration)
	if err != nil {
		return StepNode{}, fmt.Errorf("repeat duration: %w", err)
	}
	interval, err := ParseDuration(raw.Interval)
	if err != nil {
		return StepNode{}, fmt.Errorf("repeat interval: %w", err)
	}

	if raw.Count == 0 && dur == 0 {
		return StepNode{}, fmt.Errorf("repeat step requires count or duration")
	}

	if raw.Step == nil {
		return StepNode{}, fmt.Errorf("repeat step requires a child step")
	}

	child, err := parseStepNode(*raw.Step)
	if err != nil {
		return StepNode{}, fmt.Errorf("repeat child: %w", err)
	}

	return StepNode{
		Repeat: &RepeatStep{
			Count:    raw.Count,
			Duration: dur,
			Interval: interval,
			Step:     child,
			Tags:     raw.Tags,
		},
	}, nil
}
