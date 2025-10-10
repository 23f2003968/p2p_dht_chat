package discovery

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	drouting "github.com/libp2p/go-libp2p/p2p/discovery/routing"
	dutil "github.com/libp2p/go-libp2p/p2p/discovery/util"
	"github.com/multiformats/go-multiaddr"
)

// isPrivateIP checks if an IP address is private/local
func isPrivateIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}

	// Check private IPv4 ranges
	private := []struct {
		subnet string
	}{
		{"10.0.0.0/8"},
		{"172.16.0.0/12"},
		{"192.168.0.0/16"},
		{"169.254.0.0/16"}, // Link-local
		{"127.0.0.0/8"},    // Loopback
	}

	for _, block := range private {
		_, subnet, _ := net.ParseCIDR(block.subnet)
		if subnet != nil && subnet.Contains(ip) {
			return true
		}
	}

	return false
}

// filterPublicAddrs filters peer addresses to prefer public IPs
func filterPublicAddrs(addrs []multiaddr.Multiaddr) []multiaddr.Multiaddr {
	var publicAddrs []multiaddr.Multiaddr
	var privateAddrs []multiaddr.Multiaddr

	for _, addr := range addrs {
		// Extract IP from multiaddr
		ipStr, err := addr.ValueForProtocol(multiaddr.P_IP4)
		if err != nil {
			// Try IPv6
			ipStr, err = addr.ValueForProtocol(multiaddr.P_IP6)
			if err != nil {
				// If we can't extract IP, keep the address
				publicAddrs = append(publicAddrs, addr)
				continue
			}
		}

		ip := net.ParseIP(ipStr)
		if ip == nil {
			continue
		}

		if isPrivateIP(ip) {
			privateAddrs = append(privateAddrs, addr)
		} else {
			publicAddrs = append(publicAddrs, addr)
		}
	}

	// Prefer public addresses, fallback to private if no public ones
	if len(publicAddrs) > 0 {
		return publicAddrs
	}
	return privateAddrs
}

// JoinRoom announces presence and discovers peers in a room
func JoinRoom(ctx context.Context, handler PeerConnectionHandler, routingDiscovery *drouting.RoutingDiscovery, roomName, chatProtocol string) error {
	h := handler.GetHost()
	
	// Announce ourselves in this room
	go func() {
		handler.SendSystemMessage(fmt.Sprintf("📢 Announcing in room '%s'...", roomName))
		dutil.Advertise(ctx, routingDiscovery, roomName)
		handler.SendSystemMessage(fmt.Sprintf("✓ Announced! Searching for peers in '%s'...", roomName))
	}()

	// Discover peers in this room
	go func() {
		// Wait a bit for announcement to propagate
		time.Sleep(2 * time.Second)

		peerChan, err := routingDiscovery.FindPeers(ctx, roomName)
		if err != nil {
			handler.SendSystemMessage(fmt.Sprintf("⚠ Failed to search for peers: %v", err))
			return
		}

		connectedCount := 0
		peersSeen := make(map[peer.ID]bool)

		for peerInfo := range peerChan {
			if peerInfo.ID == h.ID() {
				continue
			}

			// Skip if we've already tried this peer
			if peersSeen[peerInfo.ID] {
				continue
			}
			peersSeen[peerInfo.ID] = true

			if handler.IsPeerConnected(peerInfo.ID) {
				continue
			}

			// Filter addresses to prefer public IPs
			filteredAddrs := filterPublicAddrs(peerInfo.Addrs)
			if len(filteredAddrs) == 0 {
				handler.SendSystemMessage(fmt.Sprintf("⚠ Peer %s has no reachable addresses", shortPeerID(peerInfo.ID.String())))
				continue
			}

			// Update peer info with filtered addresses
			filteredPeerInfo := peer.AddrInfo{
				ID:    peerInfo.ID,
				Addrs: filteredAddrs,
			}

			handler.SendSystemMessage(fmt.Sprintf("Found peer in room, connecting to %s...", shortPeerID(peerInfo.ID.String())))

			if err := h.Connect(ctx, filteredPeerInfo); err != nil {
				handler.SendSystemMessage(fmt.Sprintf("⚠ Failed to connect to peer: %v", err))
				continue
			}

			// Create OUTBOUND stream
			stream, err := h.NewStream(ctx, peerInfo.ID, protocol.ID(chatProtocol))
			if err != nil {
				handler.SendSystemMessage(fmt.Sprintf("⚠ Failed to create stream: %v", err))
				continue
			}

			// Track the outbound stream
			handler.AddPeer(peerInfo.ID, stream)
			handler.SendSystemMessage(fmt.Sprintf("✓ Connected to %s (outbound room)", shortPeerID(peerInfo.ID.String())))

			// Start reading from this stream
			go handler.ReadFromStream(stream)

			connectedCount++
		}

		if connectedCount == 0 {
			handler.SendSystemMessage("Waiting for peers to join the room...")
		}
	}()

	return nil
}

// shortPeerID returns a shortened peer ID for display
func shortPeerID(peerID string) string {
	if len(peerID) > 16 {
		return peerID[:8] + "..." + peerID[len(peerID)-6:]
	}
	return peerID
}

// Connect to a peer via multiaddr (manual connection)
func ConnectToPeer(ctx context.Context, handler PeerConnectionHandler, addr, chatProtocol string) error {
	h := handler.GetHost()
	
	remoteAddr, err := multiaddr.NewMultiaddr(addr)
	if err != nil {
		return fmt.Errorf("invalid multiaddr: %w", err)
	}

	peerinfo, err := peer.AddrInfoFromP2pAddr(remoteAddr)
	if err != nil {
		return fmt.Errorf("failed to parse peer info: %w", err)
	}

	if err := h.Connect(ctx, *peerinfo); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}

	_, err = h.NewStream(ctx, peerinfo.ID, protocol.ID(chatProtocol))
	if err != nil {
		return fmt.Errorf("failed to create stream: %w", err)
	}

	return nil
}
