// Package qoe provides a Go client library for measuring network quality.
// It supports three test modes: quality (Cloudflare-style), speed (Ookla-style),
// and application-specific testing for streaming, gaming, and conferencing.
package qoe

import (
	"context"
	"fmt"

	"github.com/netprofile/qoe-go/internal/client"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// Client is the main entry point for running network quality tests.
type Client struct {
	server      *protocol.ServerInfo
	progressFns []func(ProgressEvent)
	sampleFns   []func(SampleEvent)
}

// Option configures a Client.
type Option func(*Client)

// NewClient creates a new QOE client with the given options.
func NewClient(opts ...Option) *Client {
	c := &Client{}
	for _, o := range opts {
		o(c)
	}
	return c
}

// SetServer sets the measurement server to use.
func (c *Client) SetServer(server ServerInfo) {
	c.server = &protocol.ServerInfo{
		ID:                 server.ID,
		Name:               server.Name,
		Country:            server.Country,
		HTTPURL:            server.HTTPURL,
		WebRTCSignalingURL: server.WebRTCSignalingURL,
		STUNServers:        server.STUNServers,
		Enabled:            true,
	}
}

// DiscoverBestServer finds the lowest-latency server from a registry file or URL.
func (c *Client) DiscoverBestServer(registryURL string) (ServerInfo, error) {
	d := client.NewServerDiscovery(registryURL)
	s, err := d.DiscoverBest()
	if err != nil {
		return ServerInfo{}, err
	}
	c.server = s
	return ServerInfo{
		ID:                 s.ID,
		Name:               s.Name,
		Country:            s.Country,
		HTTPURL:            s.HTTPURL,
		WebRTCSignalingURL: s.WebRTCSignalingURL,
		STUNServers:        s.STUNServers,
	}, nil
}

// RunQualityTest runs a Cloudflare-style quality test measuring download, upload,
// latency (idle + loaded), and packet loss.
func (c *Client) RunQualityTest(ctx context.Context) (*QualityResults, error) {
	if c.server == nil {
		return nil, fmt.Errorf("no server configured: call SetServer or DiscoverBestServer first")
	}
	cfg := protocol.ConfigForMode(protocol.ModeQuality, nil)
	engine := client.NewMeasurementEngine(c.server, &cfg)
	r, err := engine.RunTests(nil)
	if err != nil {
		return nil, err
	}
	return &QualityResults{
		Download: BandwidthResult{
			BandwidthMbps: r.Download.BandwidthMbps,
			BandwidthBps:  r.Download.BandwidthBps,
		},
		Upload: BandwidthResult{
			BandwidthMbps: r.Upload.BandwidthMbps,
			BandwidthBps:  r.Upload.BandwidthBps,
		},
		Latency: LatencyResult{
			IdleLatencyMs:   r.Latency.IdleLatencyMs,
			LoadedLatencyMs: r.Latency.LoadedLatencyMs,
			JitterMs:        r.Latency.JitterMs,
			BufferbloatMs:   r.Latency.BufferbloatMs,
		},
		PacketLoss: PacketLossResult{
			PacketsSent:     r.PacketLoss.PacketsSent,
			PacketsReceived: r.PacketLoss.PacketsReceived,
			LossRatio:       r.PacketLoss.LossRatio,
			AverageRTTMs:    r.PacketLoss.AverageRTTMs,
		},
		QualityScore: r.QualityScore,
		ActivityRatings: ActivityRatings{
			VideoStreaming: r.ActivityRatings.VideoStreaming,
			OnlineGaming:   r.ActivityRatings.OnlineGaming,
			VideoChatting:  r.ActivityRatings.VideoChatting,
		},
	}, nil
}

// RunSpeedTest runs an Ookla-style maximum bandwidth test with parallel connections.
func (c *Client) RunSpeedTest(ctx context.Context) (*SpeedResults, error) {
	if c.server == nil {
		return nil, fmt.Errorf("no server configured: call SetServer or DiscoverBestServer first")
	}
	cfg := protocol.ConfigForMode(protocol.ModeSpeed, nil)
	engine := client.NewMeasurementEngine(c.server, &cfg)
	r, err := engine.RunTests(nil)
	if err != nil {
		return nil, err
	}
	return &SpeedResults{
		Download: BandwidthResult{
			BandwidthMbps: r.Download.BandwidthMbps,
			BandwidthBps:  r.Download.BandwidthBps,
		},
		Upload: BandwidthResult{
			BandwidthMbps: r.Upload.BandwidthMbps,
			BandwidthBps:  r.Upload.BandwidthBps,
		},
		Latency: LatencyResult{
			IdleLatencyMs: r.Latency.IdleLatencyMs,
			JitterMs:      r.Latency.JitterMs,
		},
		PacketLoss: PacketLossResult{
			LossRatio: r.PacketLoss.LossRatio,
		},
	}, nil
}

// RunApplicationTest runs application-specific tests for the given apps.
func (c *Client) RunApplicationTest(ctx context.Context, apps ...AppTest) (*ApplicationResults, error) {
	if c.server == nil {
		return nil, fmt.Errorf("no server configured: call SetServer or DiscoverBestServer first")
	}
	if len(apps) == 0 {
		return nil, fmt.Errorf("at least one app test required (Streaming, Gaming, Conference)")
	}

	protoApps := make([]protocol.AppTest, len(apps))
	for i, a := range apps {
		protoApps[i] = protocol.AppTest(a)
	}

	cfg := protocol.ConfigForMode(protocol.ModeApplication, protoApps)
	engine := client.NewMeasurementEngine(c.server, &cfg)
	r, err := engine.RunTests(nil)
	if err != nil {
		return nil, err
	}

	result := &ApplicationResults{}
	if r.ApplicationResults != nil {
		if r.ApplicationResults.StreamingResult != nil {
			sr := r.ApplicationResults.StreamingResult
			result.Streaming = &StreamingResult{
				MaxSustainedBitrateMbps: sr.MaxSustainedBitrateMbps,
				StartupLatencyMs:        sr.StartupLatencyMs,
				RebufferEvents:          sr.RebufferEvents,
				BufferHealthPercent:     sr.BufferHealthPercent,
				QualityPrediction:       sr.QualityPrediction,
			}
		}
		if r.ApplicationResults.GamingResult != nil {
			gr := r.ApplicationResults.GamingResult
			result.Gaming = &GamingResult{
				LatencyP50Ms:   gr.LatencyP50Ms,
				LatencyP99Ms:   gr.LatencyP99Ms,
				JitterStdDevMs: gr.JitterStdDevMs,
				GamingScore:    gr.GamingScore,
			}
		}
		if r.ApplicationResults.ConferenceResult != nil {
			cr := r.ApplicationResults.ConferenceResult
			result.Conference = &ConferenceResult{
				UploadSustainedMbps:    cr.UploadSustainedMbps,
				DownloadSustainedMbps:  cr.DownloadSustainedMbps,
				BidirectionalLatencyMs: cr.BidirectionalLatencyMs,
				SymmetryRatio:          cr.SymmetryRatio,
				ConferenceScore:        cr.ConferenceScore,
			}
		}
	}
	return result, nil
}

// OnProgress registers a callback invoked on test progress events.
func (c *Client) OnProgress(fn func(ProgressEvent)) {
	c.progressFns = append(c.progressFns, fn)
}

// OnSample registers a callback invoked when a new measurement sample is taken.
func (c *Client) OnSample(fn func(SampleEvent)) {
	c.sampleFns = append(c.sampleFns, fn)
}
