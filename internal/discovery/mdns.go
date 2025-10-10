package discovery

import (
	"context"
	"fmt"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
)

// PeerConnectionHandler defines interface for handling peer connections
type PeerConnectionHandler interface {
	GetHost() host.Host
	IsPeerConnected(peer.ID) bool
	AddPeer(peer.ID, network.Stream)
	SendSystemMessage(string)
	ReadFromStream(network.Stream)
	GetContext() context.Context
}

// MDNSNotifee implements mdns.Notifee for local network discovery
type MDNSNotifee struct {
	handler      PeerConnectionHandler
	chatProtocol string
}

func NewMDNSNotifee(handler PeerConnectionHandler, chatProtocol string) *MDNSNotifee {
	return &MDNSNotifee{
		handler:      handler,
		chatProtocol: chatProtocol,
	}
}

func (n *MDNSNotifee) HandlePeerFound(pi peer.AddrInfo) {
	h := n.handler.GetHost()
	
	// Don't connect to ourselves
	if pi.ID == h.ID() {
		return
	}

	// Skip if already connected
	if n.handler.IsPeerConnected(pi.ID) {
		return
	}

	n.handler.SendSystemMessage(fmt.Sprintf("🔍 mDNS discovered peer: %s, connecting...", pi.ID.String()))

	// Get context from handler
	ctx := n.handler.GetContext()
	
	// Try to connect
	if err := h.Connect(ctx, pi); err != nil {
		n.handler.SendSystemMessage(fmt.Sprintf("⚠ Failed to connect to mDNS peer: %v", err))
		return
	}

	// Create OUTBOUND stream
	stream, err := h.NewStream(ctx, pi.ID, protocol.ID(n.chatProtocol))
	if err != nil {
		n.handler.SendSystemMessage(fmt.Sprintf("⚠ Failed to create stream to mDNS peer: %v", err))
		return
	}

	// Track the outbound stream
	n.handler.AddPeer(pi.ID, stream)

	n.handler.SendSystemMessage(fmt.Sprintf("✓ Connected to %s (outbound mDNS)", pi.ID.String()))

	// Start reading from this stream
	go n.handler.ReadFromStream(stream)
}

// SetupMDNS initializes mDNS for local peer discovery
func SetupMDNS(h host.Host, handler PeerConnectionHandler, serviceName, chatProtocol string) error {
	notifee := NewMDNSNotifee(handler, chatProtocol)
	mdnsService := mdns.NewMdnsService(h, serviceName, notifee)
	
	if err := mdnsService.Start(); err != nil {
		return err
	}
	
	handler.SendSystemMessage("✓ Local network discovery (mDNS) enabled")
	return nil
}
