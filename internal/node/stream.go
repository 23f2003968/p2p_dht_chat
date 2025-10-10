package node

import (
	"bufio"
	"fmt"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
)

// ReadFromStream reads messages from a stream
func (n *P2PNode) ReadFromStream(s network.Stream) {
	remotePeer := s.Conn().RemotePeer()

	defer func() {
		s.Close()
		n.RemovePeer(remotePeer)
		n.messages <- Message{
			From:      "System",
			Content:   fmt.Sprintf("✗ Disconnected from %s", remotePeer.String()),
			Timestamp: time.Now(),
			IsSelf:    false,
		}
	}()

	r := bufio.NewReader(s)
	for {
		msg, err := r.ReadString('\n')
		if err != nil {
			return
		}
		n.messages <- Message{
			From:      remotePeer.String(),
			Content:   strings.TrimSpace(msg),
			Timestamp: time.Now(),
			IsSelf:    false,
		}
	}
}

func (n *P2PNode) SendMessage(text string) error {
	n.mu.RLock()
	peerCount := len(n.peers)

	// Copy streams to send to
	streams := make(map[string]network.Stream)
	for peerID, stream := range n.peers {
		streams[peerID.String()] = stream
	}
	n.mu.RUnlock()

	if peerCount == 0 {
		return fmt.Errorf("no connected peers (join a room with Ctrl+J or wait for local discovery)")
	}

	successCount := 0
	for peerID, stream := range streams {
		_, err := stream.Write([]byte(text + "\n"))
		if err != nil {
			n.messages <- Message{
				From:      "System",
				Content:   fmt.Sprintf("⚠ Failed to send to %s: %v", peerID, err),
				Timestamp: time.Now(),
				IsSelf:    false,
			}
			continue
		}
		successCount++
	}

	if successCount == 0 {
		return fmt.Errorf("failed to send to any peers")
	}

	n.messages <- Message{
		From:      "You",
		Content:   text,
		Timestamp: time.Now(),
		IsSelf:    true,
	}

	return nil
}
