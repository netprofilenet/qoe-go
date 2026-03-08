package client

import (
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// PacketLossTester measures packet loss
type PacketLossTester struct {
	serverInfo *protocol.ServerInfo
	config     *protocol.TestConfig
}

// NewPacketLossTester creates a new packet loss tester
func NewPacketLossTester(server *protocol.ServerInfo, config *protocol.TestConfig) *PacketLossTester {
	return &PacketLossTester{
		serverInfo: server,
		config:     config,
	}
}

// Measure performs packet loss measurement
func (plt *PacketLossTester) Measure() (*protocol.PacketLossResult, error) {
	// Create WebRTC client
	client, err := NewWebRTCClient(plt.serverInfo, plt.config.AuthToken)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	dc, err := client.Connect()
	if err != nil {
		return nil, err
	}

	// Perform test
	return plt.performTest(dc)
}

func (plt *PacketLossTester) performTest(dc *webrtc.DataChannel) (*protocol.PacketLossResult, error) {
	packetCount := plt.config.PacketLossCount
	duration := time.Duration(plt.config.PacketLossDuration) * time.Second
	interval := duration / time.Duration(packetCount)

	sentPackets := make(map[uint32]uint64)
	receivedPackets := make(map[uint32]struct {
		clientTs uint64
		recvTime uint64
		serverTs *uint64
	})

	var mu sync.Mutex

	// Set up message handler
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		recvTime := uint64(time.Now().UnixMicro())

		packet, err := protocol.DeserializeWebRTCPacket(msg.Data)
		if err != nil {
			return
		}

		mu.Lock()
		receivedPackets[packet.Sequence] = struct {
			clientTs uint64
			recvTime uint64
			serverTs *uint64
		}{
			clientTs: packet.ClientTimestamp,
			recvTime: recvTime,
			serverTs: packet.ServerTimestamp,
		}
		mu.Unlock()
	})

	// Send packets
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for seq := uint32(0); seq < packetCount; seq++ {
		<-ticker.C

		timestamp := uint64(time.Now().UnixMicro())
		packet := protocol.NewWebRTCPacket(seq, timestamp)

		data := packet.Serialize()
		if err := dc.Send(data); err != nil {
			continue
		}

		mu.Lock()
		sentPackets[seq] = timestamp
		mu.Unlock()
	}

	// Wait for remaining responses
	time.Sleep(2 * time.Second)

	// Calculate statistics
	mu.Lock()
	defer mu.Unlock()

	packetsSent := uint32(len(sentPackets))
	packetsReceived := uint32(len(receivedPackets))
	lossRatio := 1.0 - (float64(packetsReceived) / float64(packetsSent))

	var rtts []float64
	var samples []protocol.PacketSample

	for seq, sendTime := range sentPackets {
		sample := protocol.PacketSample{
			Sequence:        seq,
			SentTimestampUs: sendTime,
		}

		if recv, ok := receivedPackets[seq]; ok {
			rttUs := recv.recvTime - sendTime
			rttMs := float64(rttUs) / 1000.0
			rtts = append(rtts, rttMs)

			sample.ReceivedTimestampUs = &recv.recvTime
			sample.RTTMs = &rttMs
		}

		samples = append(samples, sample)
	}

	avgRTT := 0.0
	if len(rtts) > 0 {
		sum := 0.0
		for _, rtt := range rtts {
			sum += rtt
		}
		avgRTT = sum / float64(len(rtts))
	}

	return &protocol.PacketLossResult{
		PacketsSent:     packetsSent,
		PacketsReceived: packetsReceived,
		LossRatio:       lossRatio,
		AverageRTTMs:    avgRTT,
		Packets:         samples,
	}, nil
}
