package testplan

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/netprofile/qoe-go/internal/client"
	"github.com/netprofile/qoe-go/internal/protocol"
	"github.com/pion/webrtc/v4"
)

// RunnerOptions configures plan execution.
type RunnerOptions struct {
	Server    *protocol.ServerInfo
	AuthToken string
	OnMetric  func(TaggedMetric)
}

// Runner walks a TestPlan tree and executes each step.
type Runner struct{}

// NewRunner creates a new Runner.
func NewRunner() *Runner { return &Runner{} }

// Run executes a plan and returns the result.
func (r *Runner) Run(ctx context.Context, plan *TestPlan, opts RunnerOptions) *PlanResult {
	start := time.Now()
	collector := NewMetricCollector()
	if opts.OnMetric != nil {
		collector.Subscribe(opts.OnMetric)
	}

	state := &runState{
		opts:      opts,
		collector: collector,
		planTags:  plan.Tags,
		planStart: start,
		client: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 64,
				MaxConnsPerHost:     0, // unlimited
				IdleConnTimeout:     90 * time.Second,
				DisableCompression:  true,
			},
		},
		uploadBufs:  make(map[int64][]byte),
		wsConns:     make(map[string]*WSTransferConn),
		rtcClients:  make(map[string]*client.WebRTCClient),
		rtcChannels: make(map[string]*webrtc.DataChannel),
	}

	err := state.runSteps(ctx, plan.Steps, plan.Tags, "")

	// Close all WebSocket transfer connections
	for _, conn := range state.wsConns {
		conn.Close()
	}

	// Close all WebRTC connections
	for _, rtcClient := range state.rtcClients {
		rtcClient.Close()
	}

	metrics := collector.All()

	return &PlanResult{
		Success:  err == nil,
		Duration: time.Since(start),
		Metrics:  metrics,
		Error:    err,
	}
}

type runState struct {
	opts      RunnerOptions
	collector *MetricCollector
	planTags  map[string]string
	planStart time.Time
	client    *http.Client

	// Pre-allocated upload buffers keyed by size, reused across requests.
	uploadBufs   map[int64][]byte
	uploadBufsMu sync.Mutex

	// WebSocket transfer connections by wsConnect step ID.
	wsConns   map[string]*WSTransferConn
	wsConnsMu sync.Mutex

	// WebRTC connections by connect step ID.
	rtcClients   map[string]*client.WebRTCClient
	rtcChannels  map[string]*webrtc.DataChannel
	rtcClientsMu sync.Mutex
}

// getUploadBuf returns a pre-filled random buffer of the given size.
// Allocates once per unique size, then reuses.
func (s *runState) getUploadBuf(size int64) []byte {
	s.uploadBufsMu.Lock()
	defer s.uploadBufsMu.Unlock()

	if buf, ok := s.uploadBufs[size]; ok {
		return buf
	}
	buf := make([]byte, size)
	rand.Read(buf)
	s.uploadBufs[size] = buf
	return buf
}

func (s *runState) runSteps(ctx context.Context, steps []StepNode, parentTags map[string]string, pathPrefix string) error {
	for i, step := range steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		path := fmt.Sprintf("%s[%d]", pathPrefix, i)
		if err := s.runNode(ctx, step, parentTags, path); err != nil {
			return err
		}
	}
	return nil
}

func (s *runState) runNode(ctx context.Context, node StepNode, parentTags map[string]string, path string) error {
	switch {
	case node.Primitive != nil:
		return s.runPrimitive(ctx, node.Primitive, parentTags, path)
	case node.Group != nil:
		return s.runGroup(ctx, node.Group, parentTags, path)
	case node.Repeat != nil:
		return s.runRepeat(ctx, node.Repeat, parentTags, path)
	default:
		return fmt.Errorf("empty step node at %s", path)
	}
}

func (s *runState) runPrimitive(ctx context.Context, step *PrimitiveStep, parentTags map[string]string, path string) error {
	tags := mergeTags(parentTags, step.Tags)

	switch step.Type {
	case StepDownload:
		if step.Transport == "ws" {
			return s.execWSDownload(step, tags, path)
		}
		return s.execDownload(ctx, step, tags, path)
	case StepUpload:
		if step.Transport == "ws" {
			return s.execWSUpload(step, tags, path)
		}
		return s.execUpload(ctx, step, tags, path)
	case StepLatency:
		return s.execLatency(ctx, step, tags, path)
	case StepConnect:
		return s.execConnect(step, tags, path)
	case StepWSConnect:
		return s.execWSConnect(step, tags, path)
	case StepPacketStream:
		return s.execPacketStream(ctx, step, tags, path)
	default:
		return fmt.Errorf("unknown primitive type: %s", step.Type)
	}
}

func (s *runState) execDownload(ctx context.Context, step *PrimitiveStep, tags map[string]string, path string) error {
	url := fmt.Sprintf("%s/__down?bytes=%d", s.opts.Server.HTTPURL, step.Bytes)

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	if s.opts.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.opts.AuthToken)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	bytesRead, err := io.Copy(io.Discard, resp.Body)
	if err != nil {
		return err
	}

	dur := time.Since(start)
	durSec := dur.Seconds()
	if durSec < 0.000001 {
		durSec = 0.000001
	}
	bps := float64(bytesRead*8) / durSec

	s.collector.Collect(TaggedMetric{
		Timestamp: time.Since(s.planStart).Seconds(),
		Primitive: string(StepDownload),
		StepPath:  path,
		Tags:      tags,
		Data: map[string]interface{}{
			"bytes":     float64(bytesRead),
			"duration":  durSec,
			"bandwidth": bps,
		},
	})
	return nil
}

func (s *runState) execUpload(ctx context.Context, step *PrimitiveStep, tags map[string]string, path string) error {
	size := step.Bytes
	buf := s.getUploadBuf(size)

	url := fmt.Sprintf("%s/__up", s.opts.Server.HTTPURL)

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	if s.opts.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.opts.AuthToken)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	dur := time.Since(start)
	durSec := dur.Seconds()
	if durSec < 0.000001 {
		durSec = 0.000001
	}
	bps := float64(size*8) / durSec

	s.collector.Collect(TaggedMetric{
		Timestamp: time.Since(s.planStart).Seconds(),
		Primitive: string(StepUpload),
		StepPath:  path,
		Tags:      tags,
		Data: map[string]interface{}{
			"bytes":     float64(size),
			"duration":  durSec,
			"bandwidth": bps,
		},
	})
	return nil
}

func (s *runState) execLatency(ctx context.Context, step *PrimitiveStep, tags map[string]string, path string) error {
	url := fmt.Sprintf("%s/__latency", s.opts.Server.HTTPURL)

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	if s.opts.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.opts.AuthToken)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()

	rtt := time.Since(start)

	s.collector.Collect(TaggedMetric{
		Timestamp: time.Since(s.planStart).Seconds(),
		Primitive: string(StepLatency),
		StepPath:  path,
		Tags:      tags,
		Data: map[string]interface{}{
			"latency": float64(rtt.Microseconds()) / 1000.0,
		},
	})
	return nil
}

func (s *runState) execWSConnect(step *PrimitiveStep, tags map[string]string, path string) error {
	if step.ID == "" {
		return fmt.Errorf("wsConnect requires id")
	}
	start := time.Now()
	conn, err := OpenWSTransfer(s.opts.Server.HTTPURL, s.opts.AuthToken)
	if err != nil {
		return fmt.Errorf("wsConnect: %w", err)
	}

	s.wsConnsMu.Lock()
	s.wsConns[step.ID] = conn
	s.wsConnsMu.Unlock()

	s.collector.Collect(TaggedMetric{
		Timestamp: time.Since(s.planStart).Seconds(),
		Primitive: string(StepWSConnect),
		StepPath:  path,
		Tags:      tags,
		Data: map[string]interface{}{
			"duration": time.Since(start).Seconds(),
		},
	})
	return nil
}

func (s *runState) getOrCreateWSConn(key string) (*WSTransferConn, error) {
	s.wsConnsMu.Lock()
	conn, ok := s.wsConns[key]
	s.wsConnsMu.Unlock()
	if ok {
		return conn, nil
	}
	// Open new connection
	newConn, err := OpenWSTransfer(s.opts.Server.HTTPURL, s.opts.AuthToken)
	if err != nil {
		return nil, err
	}
	s.wsConnsMu.Lock()
	s.wsConns[key] = newConn
	s.wsConnsMu.Unlock()
	return newConn, nil
}

func (s *runState) execWSDownload(step *PrimitiveStep, tags map[string]string, path string) error {
	// Use connectionRef if set, otherwise auto-open keyed by path prefix (per-worker)
	key := step.ConnectionRef
	if key == "" {
		// Extract worker path: e.g. "[2]/ramp[3]/iter[0]" -> "[2]/ramp[3]"
		if idx := strings.LastIndex(path, "/iter["); idx >= 0 {
			key = "auto-ws:" + path[:idx]
		} else {
			key = "auto-ws:" + path
		}
	}
	conn, err := s.getOrCreateWSConn(key)
	if err != nil {
		return fmt.Errorf("ws download connect: %w", err)
	}

	bytesReceived, dur, err := conn.Download(step.Bytes)
	if err != nil {
		return err
	}

	durSec := dur.Seconds()
	if durSec < 0.000001 {
		durSec = 0.000001
	}
	bps := float64(bytesReceived*8) / durSec

	s.collector.Collect(TaggedMetric{
		Timestamp: time.Since(s.planStart).Seconds(),
		Primitive: string(StepDownload),
		StepPath:  path,
		Tags:      tags,
		Data: map[string]interface{}{
			"bytes":     float64(bytesReceived),
			"duration":  durSec,
			"bandwidth": bps,
		},
	})
	return nil
}

func (s *runState) execWSUpload(step *PrimitiveStep, tags map[string]string, path string) error {
	key := step.ConnectionRef
	if key == "" {
		if idx := strings.LastIndex(path, "/iter["); idx >= 0 {
			key = "auto-ws:" + path[:idx]
		} else {
			key = "auto-ws:" + path
		}
	}
	conn, err := s.getOrCreateWSConn(key)
	if err != nil {
		return fmt.Errorf("ws upload connect: %w", err)
	}

	bytesSent, dur, err := conn.Upload(step.Bytes)
	if err != nil {
		return err
	}

	durSec := dur.Seconds()
	if durSec < 0.000001 {
		durSec = 0.000001
	}
	bps := float64(bytesSent*8) / durSec

	s.collector.Collect(TaggedMetric{
		Timestamp: time.Since(s.planStart).Seconds(),
		Primitive: string(StepUpload),
		StepPath:  path,
		Tags:      tags,
		Data: map[string]interface{}{
			"bytes":     float64(bytesSent),
			"duration":  durSec,
			"bandwidth": bps,
		},
	})
	return nil
}

func (s *runState) execConnect(step *PrimitiveStep, tags map[string]string, path string) error {
	if step.ID == "" {
		return fmt.Errorf("connect step requires id")
	}
	if s.opts.Server.WebRTCSignalingURL == "" {
		// No signaling URL configured — skip gracefully
		return nil
	}

	start := time.Now()
	rtcClient, err := client.NewWebRTCClient(s.opts.Server, s.opts.AuthToken)
	if err != nil {
		// WebRTC not available — skip gracefully
		return nil
	}

	// Connect with a timeout — Connect() can block forever if signaling fails
	type connectResult struct {
		dc  *webrtc.DataChannel
		err error
	}
	ch := make(chan connectResult, 1)
	go func() {
		dc, err := rtcClient.Connect()
		ch <- connectResult{dc, err}
	}()

	const connectTimeout = 10 * time.Second
	select {
	case res := <-ch:
		if res.err != nil {
			rtcClient.Close()
			// WebRTC connection failed — skip gracefully
			return nil
		}
		s.rtcClientsMu.Lock()
		s.rtcClients[step.ID] = rtcClient
		s.rtcChannels[step.ID] = res.dc
		s.rtcClientsMu.Unlock()

		s.collector.Collect(TaggedMetric{
			Timestamp: time.Since(s.planStart).Seconds(),
			Primitive: string(StepConnect),
			StepPath:  path,
			Tags:      tags,
			Data: map[string]interface{}{
				"duration": time.Since(start).Seconds(),
			},
		})
	case <-time.After(connectTimeout):
		rtcClient.Close()
		// Timed out — skip gracefully
	}
	return nil
}

func (s *runState) execPacketStream(ctx context.Context, step *PrimitiveStep, tags map[string]string, path string) error {
	s.rtcClientsMu.Lock()
	dc, ok := s.rtcChannels[step.ConnectionRef]
	s.rtcClientsMu.Unlock()

	if !ok {
		// Connection was skipped (no signaling URL) — skip gracefully
		return nil
	}

	count := step.Count
	interval := step.Interval
	if count == 0 && step.Duration > 0 && interval > 0 {
		count = int(step.Duration / interval)
	}
	if count == 0 {
		return fmt.Errorf("packetStream: count or duration+interval required")
	}
	if interval == 0 {
		interval = 10 * time.Millisecond
	}

	// Track sent and received packets
	type recvInfo struct {
		sendTime time.Time
		rttMs    float64
	}
	var mu sync.Mutex
	sent := 0
	received := make(map[uint32]recvInfo)

	// Set up receive handler
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		recvTime := time.Now()
		packet, err := protocol.DeserializeWebRTCPacket(msg.Data)
		if err != nil {
			return
		}
		mu.Lock()
		// RTT = receive time - original send time (stored as client timestamp in microseconds)
		sendTime := time.UnixMicro(int64(packet.ClientTimestamp))
		rttMs := float64(recvTime.Sub(sendTime).Microseconds()) / 1000.0
		received[packet.Sequence] = recvInfo{sendTime: sendTime, rttMs: rttMs}
		mu.Unlock()
	})

	// Send packets at the configured interval
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for seq := uint32(0); seq < uint32(count); seq++ {
		select {
		case <-ctx.Done():
			goto done
		case <-ticker.C:
		}

		timestamp := uint64(time.Now().UnixMicro())
		packet := protocol.NewWebRTCPacket(seq, timestamp)

		if err := dc.Send(packet.Serialize()); err != nil {
			continue
		}
		sent++
	}

	// Wait for straggler responses
	time.Sleep(2 * time.Second)

done:
	mu.Lock()
	packetsSent := sent
	packetsReceived := len(received)
	lossRatio := 0.0
	if packetsSent > 0 {
		lossRatio = 1.0 - (float64(packetsReceived) / float64(packetsSent))
	}
	avgRTT := 0.0
	if packetsReceived > 0 {
		sum := 0.0
		for _, r := range received {
			sum += r.rttMs
		}
		avgRTT = sum / float64(packetsReceived)
	}
	mu.Unlock()

	s.collector.Collect(TaggedMetric{
		Timestamp: time.Since(s.planStart).Seconds(),
		Primitive: string(StepPacketStream),
		StepPath:  path,
		Tags:      tags,
		Data: map[string]interface{}{
			"packetsSent":     float64(packetsSent),
			"packetsReceived": float64(packetsReceived),
			"lossRatio":       lossRatio,
			"avgRttMs":        avgRTT,
		},
	})
	return nil
}

func (s *runState) runGroup(ctx context.Context, group *GroupStep, parentTags map[string]string, path string) error {
	tags := mergeTags(parentTags, group.Tags)

	if group.Mode == "parallel" {
		if group.Ramp != nil && len(group.Steps) >= 1 {
			return s.runRamp(ctx, group, tags, path)
		}
		return s.runParallel(ctx, group, tags, path)
	}
	return s.runSteps(ctx, group.Steps, tags, path)
}

func (s *runState) runParallel(ctx context.Context, group *GroupStep, tags map[string]string, path string) error {
	steps := group.Steps

	var wg sync.WaitGroup
	errCh := make(chan error, len(steps))

	// Semaphore for concurrency limiting
	var sem chan struct{}
	if group.Concurrency > 0 {
		sem = make(chan struct{}, group.Concurrency)
	}

	for i, step := range steps {
		wg.Add(1)
		childPath := fmt.Sprintf("%s[%d]", path, i)
		step := step

		go func() {
			defer wg.Done()
			if sem != nil {
				sem <- struct{}{}
				defer func() { <-sem }()
			}
			if err := s.runNode(ctx, step, tags, childPath); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	// Return first error if any
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *runState) runRamp(ctx context.Context, group *GroupStep, tags map[string]string, path string) error {
	ramp := group.Ramp
	template := group.Steps[0]
	sideSteps := group.Steps[1:]

	var wg sync.WaitGroup
	errCh := make(chan error, ramp.Max+len(sideSteps))

	// Launch side steps (e.g. latency probes) immediately
	for i, step := range sideSteps {
		wg.Add(1)
		childPath := fmt.Sprintf("%s/side[%d]", path, i)
		step := step
		go func() {
			defer wg.Done()
			if err := s.runNode(ctx, step, tags, childPath); err != nil {
				errCh <- err
			}
		}()
	}

	// Spawn a worker goroutine running the template step
	workerIdx := 0
	spawnWorker := func() {
		wg.Add(1)
		idx := workerIdx
		workerIdx++
		go func() {
			defer wg.Done()
			childPath := fmt.Sprintf("%s/ramp[%d]", path, idx)
			if err := s.runNode(ctx, template, tags, childPath); err != nil {
				errCh <- err
			}
		}()
	}

	// Start initial workers
	for i := 0; i < ramp.Min; i++ {
		spawnWorker()
	}

	// Ramp loop: periodically check throughput and add workers
	currentWorkers := ramp.Min
	prevThroughput := 0.0

	for currentWorkers < ramp.Max {
		select {
		case <-ctx.Done():
			goto done
		case <-time.After(ramp.Interval):
		}

		// Sum bandwidth from recent metrics in this group's phase
		phase := ""
		if tags != nil {
			phase = tags["phase"]
		}
		recentBW := 0.0
		cutoff := time.Since(s.planStart).Seconds() - ramp.Interval.Seconds()
		for _, m := range s.collector.All() {
			if m.Tags["phase"] == phase && m.Timestamp >= cutoff {
				if bw, ok := m.Data["bandwidth"].(float64); ok {
					recentBW += bw
				}
			}
		}

		if prevThroughput > 0 {
			gain := (recentBW - prevThroughput) / prevThroughput
			if gain < ramp.PlateauThreshold {
				break // throughput plateaued
			}
		}

		prevThroughput = recentBW
		spawnWorker()
		currentWorkers++
	}

done:
	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *runState) runRepeat(ctx context.Context, repeat *RepeatStep, parentTags map[string]string, path string) error {
	tags := mergeTags(parentTags, repeat.Tags)

	if repeat.Duration > 0 {
		return s.runRepeatDuration(ctx, repeat, tags, path)
	}
	return s.runRepeatCount(ctx, repeat, tags, path)
}

func (s *runState) runRepeatCount(ctx context.Context, repeat *RepeatStep, tags map[string]string, path string) error {
	for i := 0; i < repeat.Count; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		childPath := fmt.Sprintf("%s/iter[%d]", path, i)
		if err := s.runNode(ctx, repeat.Step, tags, childPath); err != nil {
			return err
		}
		if repeat.Interval > 0 && i < repeat.Count-1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(repeat.Interval):
			}
		}
	}
	return nil
}

func (s *runState) runRepeatDuration(ctx context.Context, repeat *RepeatStep, tags map[string]string, path string) error {
	deadline := time.Now().Add(repeat.Duration)
	i := 0
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		childPath := fmt.Sprintf("%s/iter[%d]", path, i)
		if err := s.runNode(ctx, repeat.Step, tags, childPath); err != nil {
			return err
		}
		i++
		if repeat.Interval > 0 && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(repeat.Interval):
			}
		}
	}
	return nil
}

// mergeTags merges parent and child tags, child wins on conflict.
func mergeTags(parent, child map[string]string) map[string]string {
	if len(child) == 0 {
		return parent
	}
	merged := make(map[string]string, len(parent)+len(child))
	for k, v := range parent {
		merged[k] = v
	}
	for k, v := range child {
		merged[k] = v
	}
	return merged
}
