package protocol

import (
	"encoding/binary"
	"errors"
)

// WebRTCPacket is a fixed 48-byte packet for packet loss measurement
type WebRTCPacket struct {
	Sequence        uint32  // 4 bytes
	ClientTimestamp uint64  // 8 bytes
	ServerTimestamp *uint64 // 8 bytes (nullable)
	Payload         [32]byte // 32 bytes
}

// NewWebRTCPacket creates a new packet with sequence and timestamp
func NewWebRTCPacket(sequence uint32, timestamp uint64) *WebRTCPacket {
	return &WebRTCPacket{
		Sequence:        sequence,
		ClientTimestamp: timestamp,
		Payload:         [32]byte{},
	}
}

// Serialize converts packet to 48 bytes
func (p *WebRTCPacket) Serialize() []byte {
	buf := make([]byte, 48)
	binary.LittleEndian.PutUint32(buf[0:4], p.Sequence)
	binary.LittleEndian.PutUint64(buf[4:12], p.ClientTimestamp)

	if p.ServerTimestamp != nil {
		binary.LittleEndian.PutUint64(buf[12:20], *p.ServerTimestamp)
	}

	copy(buf[16:48], p.Payload[:])
	return buf
}

// DeserializeWebRTCPacket parses 48 bytes into packet
func DeserializeWebRTCPacket(data []byte) (*WebRTCPacket, error) {
	if len(data) != 48 {
		return nil, errors.New("invalid packet size: expected 48 bytes")
	}

	packet := &WebRTCPacket{
		Sequence:        binary.LittleEndian.Uint32(data[0:4]),
		ClientTimestamp: binary.LittleEndian.Uint64(data[4:12]),
	}

	serverTs := binary.LittleEndian.Uint64(data[12:20])
	if serverTs != 0 {
		packet.ServerTimestamp = &serverTs
	}

	copy(packet.Payload[:], data[16:48])
	return packet, nil
}

// SignalingMessage represents WebSocket signaling messages
type SignalingMessage struct {
	Type          string  `json:"type"` // "offer", "answer", "ice", "error"
	SDP           string  `json:"sdp,omitempty"`
	Candidate     string  `json:"candidate,omitempty"`
	SDPMid        *string `json:"sdpMid,omitempty"`
	SDPMLineIndex *uint16 `json:"sdpMLineIndex,omitempty"`
	Message       string  `json:"message,omitempty"`
}

// TimingInfo captures request timing details
type TimingInfo struct {
	RequestStart       float64 `json:"request_start"`
	ResponseStart      float64 `json:"response_start"`
	ResponseEnd        float64 `json:"response_end"`
	ServerProcessingUs uint64  `json:"server_processing_us"`
}

// Direction represents upload or download
type Direction string

const (
	DirectionDownload Direction = "download"
	DirectionUpload   Direction = "upload"
)
