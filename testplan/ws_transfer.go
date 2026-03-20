package testplan

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// WSTransferConn is a persistent WebSocket connection for bandwidth testing.
type WSTransferConn struct {
	conn *websocket.Conn
}

// OpenWSTransfer opens a WebSocket transfer connection to the server.
func OpenWSTransfer(httpURL, authToken string) (*WSTransferConn, error) {
	// Convert http(s) to ws(s)
	wsURL := strings.Replace(httpURL, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/ws/transfer"
	if authToken != "" {
		wsURL += "?token=" + authToken
	}

	dialer := websocket.Dialer{
		ReadBufferSize:  1024 * 1024,
		WriteBufferSize: 1024 * 1024,
	}

	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("ws transfer dial: %w", err)
	}

	conn.SetReadLimit(64 * 1024 * 1024)

	return &WSTransferConn{conn: conn}, nil
}

// Download requests `bytes` from the server and returns the bandwidth measurement.
func (c *WSTransferConn) Download(bytes int64) (bytesReceived int64, duration time.Duration, err error) {
	start := time.Now()

	if err := c.conn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("download %d", bytes))); err != nil {
		return 0, 0, fmt.Errorf("ws download send: %w", err)
	}

	var received int64
	for {
		msgType, msg, err := c.conn.ReadMessage()
		if err != nil {
			return received, time.Since(start), fmt.Errorf("ws download read: %w", err)
		}
		if msgType == websocket.BinaryMessage {
			received += int64(len(msg))
		} else if msgType == websocket.TextMessage {
			text := string(msg)
			if strings.HasPrefix(text, "done ") {
				return received, time.Since(start), nil
			}
			if strings.HasPrefix(text, "error ") {
				return received, time.Since(start), fmt.Errorf("server: %s", text)
			}
		}
	}
}

// Upload sends `bytes` of random data to the server and returns the bandwidth measurement.
func (c *WSTransferConn) Upload(bytes int64) (bytesSent int64, duration time.Duration, err error) {
	start := time.Now()

	if err := c.conn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("upload %d", bytes))); err != nil {
		return 0, 0, fmt.Errorf("ws upload send cmd: %w", err)
	}

	// Send data in 1MB chunks
	const chunkSize = 1024 * 1024
	remaining := bytes
	buf := make([]byte, chunkSize)
	rand.Read(buf)

	for remaining > 0 {
		chunk := int64(chunkSize)
		if chunk > remaining {
			chunk = remaining
			buf = buf[:chunk]
		}
		if err := c.conn.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			return bytes - remaining, time.Since(start), fmt.Errorf("ws upload send data: %w", err)
		}
		remaining -= chunk
	}

	if err := c.conn.WriteMessage(websocket.TextMessage, []byte("done")); err != nil {
		return bytes, time.Since(start), fmt.Errorf("ws upload send done: %w", err)
	}

	// Wait for server acknowledgment
	for {
		msgType, msg, err := c.conn.ReadMessage()
		if err != nil {
			return bytes, time.Since(start), fmt.Errorf("ws upload read ack: %w", err)
		}
		if msgType == websocket.TextMessage {
			text := string(msg)
			if strings.HasPrefix(text, "ok ") {
				_, _ = strconv.ParseInt(strings.TrimPrefix(text, "ok "), 10, 64)
				return bytes, time.Since(start), nil
			}
			if strings.HasPrefix(text, "error ") {
				return bytes, time.Since(start), fmt.Errorf("server: %s", text)
			}
		}
	}
}

// Close closes the WebSocket connection.
func (c *WSTransferConn) Close() error {
	return c.conn.Close()
}
