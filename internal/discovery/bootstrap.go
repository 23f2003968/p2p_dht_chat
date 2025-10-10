package discovery

import (
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/multiformats/go-multiaddr"
)

// DefaultBootstrapPeers returns the default IPFS bootstrap nodes
func DefaultBootstrapPeers() []string {
	return []string{
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmNnooDu7bfjPFoTZYxMNLWUQJyrVwtbZg5gBMjTezGAJN",
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmQCU2EcMqAqQPR2i9bChDtGNJchTbq5TbXJJ16u19uLTa",
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmbLHAnMoJPWSCR5Zhtx6BHJX9KiKNN6tpvbUcqanj75Nb",
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmcZf59bWwK5XFi76CZX8cbJ4BhTzzA3gU1ZjYZcYW3dwt",
	}
}

// ParseBootstrapPeers converts bootstrap peer strings to AddrInfo
func ParseBootstrapPeers(bootstrapPeers []string) []peer.AddrInfo {
	var bootstrapAddrInfos []peer.AddrInfo
	for _, addrStr := range bootstrapPeers {
		addr, err := multiaddr.NewMultiaddr(addrStr)
		if err != nil {
			continue
		}
		peerInfo, err := peer.AddrInfoFromP2pAddr(addr)
		if err != nil {
			continue
		}
		bootstrapAddrInfos = append(bootstrapAddrInfos, *peerInfo)
	}
	return bootstrapAddrInfos
}

// BootstrapResult contains the result of bootstrap operation
type BootstrapResult struct {
	ConnectedCount int
	TotalCount     int
	Success        bool
	Message        string
}

// BootstrapDHT bootstraps the DHT and connects to bootstrap peers
func BootstrapDHT(ctx context.Context, h host.Host, kadDHT *dht.IpfsDHT, bootstrapAddrInfos []peer.AddrInfo) BootstrapResult {
	result := BootstrapResult{
		TotalCount: len(bootstrapAddrInfos),
	}

	if err := kadDHT.Bootstrap(ctx); err != nil {
		result.Success = false
		result.Message = "⚠ DHT bootstrap failed - only local discovery available"
		return result
	}

	// Try to connect to bootstrap peers
	connectedCount := 0
	for _, peerInfo := range bootstrapAddrInfos {
		if err := h.Connect(ctx, peerInfo); err == nil {
			connectedCount++
		}
	}

	result.ConnectedCount = connectedCount
	if connectedCount > 0 {
		result.Success = true
		result.Message = fmt.Sprintf("✓ Connected to %d bootstrap nodes - internet discovery enabled", connectedCount)
	} else {
		result.Success = false
		result.Message = "⚠ No bootstrap nodes reachable - only local discovery available"
	}

	return result
}

type MessageCallback func(string)

// BootstrapAsync performs DHT bootstrap asynchronously
func BootstrapAsync(ctx context.Context, h host.Host, kadDHT *dht.IpfsDHT, bootstrapAddrInfos []peer.AddrInfo, msgCallback MessageCallback) {
	go func() {
		// Small delay to let the host initialize
		time.Sleep(500 * time.Millisecond)
		
		result := BootstrapDHT(ctx, h, kadDHT, bootstrapAddrInfos)
		if msgCallback != nil {
			msgCallback(result.Message)
		}
	}()
}
