package client

import (
	"errors"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/netprofile/qoe-go/internal/protocol"
)

// WebRTCClient manages WebRTC connection
type WebRTCClient struct {
	serverInfo     *protocol.ServerInfo
	authToken      string
	peerConnection *webrtc.PeerConnection
	dataChannel    *webrtc.DataChannel
	wsConn         *websocket.Conn
}

// NewWebRTCClient creates a new WebRTC client
func NewWebRTCClient(server *protocol.ServerInfo, authToken string) (*WebRTCClient, error) {
	return &WebRTCClient{
		serverInfo: server,
		authToken:  authToken,
	}, nil
}

// Connect establishes WebRTC connection
func (wc *WebRTCClient) Connect() (*webrtc.DataChannel, error) {
	// Connect to signaling server
	signalingURL := wc.serverInfo.WebRTCSignalingURL
	if wc.authToken != "" {
		sep := "?"
		if strings.Contains(signalingURL, "?") {
			sep = "&"
		}
		signalingURL += sep + "token=" + wc.authToken
	}
	wsConn, _, err := websocket.DefaultDialer.Dial(signalingURL, nil)
	if err != nil {
		return nil, err
	}
	wc.wsConn = wsConn

	// Create peer connection
	config := webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{},
	}

	for _, stun := range wc.serverInfo.STUNServers {
		config.ICEServers = append(config.ICEServers, webrtc.ICEServer{
			URLs: []string{stun},
		})
	}

	pc, err := webrtc.NewPeerConnection(config)
	if err != nil {
		return nil, err
	}
	wc.peerConnection = pc

	// Create data channel
	dc, err := pc.CreateDataChannel("packet-loss", nil)
	if err != nil {
		return nil, err
	}
	wc.dataChannel = dc

	// Set up ICE candidate handler
	pc.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate != nil {
			msg := protocol.SignalingMessage{
				Type:      "ice",
				Candidate: candidate.ToJSON().Candidate,
			}
			wc.wsConn.WriteJSON(msg)
		}
	})

	// Create offer
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return nil, err
	}

	if err := pc.SetLocalDescription(offer); err != nil {
		return nil, err
	}

	// Send offer via signaling
	offerMsg := protocol.SignalingMessage{
		Type: "offer",
		SDP:  offer.SDP,
	}

	if err := wc.wsConn.WriteJSON(offerMsg); err != nil {
		return nil, err
	}

	// Wait for answer
	var answerMsg protocol.SignalingMessage
	if err := wc.wsConn.ReadJSON(&answerMsg); err != nil {
		return nil, err
	}

	if answerMsg.Type != "answer" {
		return nil, errors.New("expected answer")
	}

	answer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  answerMsg.SDP,
	}

	if err := pc.SetRemoteDescription(answer); err != nil {
		return nil, err
	}

	// Read ICE candidates from the server in the background.
	// The server sends candidates via WebSocket after the answer.
	go func() {
		for {
			var msg protocol.SignalingMessage
			if err := wc.wsConn.ReadJSON(&msg); err != nil {
				return
			}
			if msg.Type == "ice" && msg.Candidate != "" {
				pc.AddICECandidate(webrtc.ICECandidateInit{
					Candidate: msg.Candidate,
				})
			}
		}
	}()

	// Wait for data channel to open
	ready := make(chan struct{})
	dc.OnOpen(func() {
		close(ready)
	})

	<-ready

	return dc, nil
}

// Close closes the connection
func (wc *WebRTCClient) Close() error {
	if wc.peerConnection != nil {
		wc.peerConnection.Close()
	}
	if wc.wsConn != nil {
		wc.wsConn.Close()
	}
	return nil
}
