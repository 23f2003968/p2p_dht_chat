package config

import (
	"context"
	"fmt"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/multiformats/go-multiaddr"

	"p2p/internal/discovery"
)

// CreateHost creates a new libp2p host
func CreateHost() (host.Host, error) {
	// Create IPv6 multiaddr to listen on port 8080
	maddr, err := multiaddr.NewMultiaddr("/ip6/::/tcp/8080")
	if err != nil {
		return nil, fmt.Errorf("failed to create multiaddr: %w", err)
	}

	h, err := libp2p.New(
		libp2p.ListenAddrs(maddr),
		libp2p.EnableHolePunching(),
	)
	if err != nil {
		return nil, err
	}

	return h, nil
}

// CreateDHT creates and configures a DHT
func CreateDHT(ctx context.Context, h host.Host) (*dht.IpfsDHT, error) {
	bootstrapPeers := discovery.DefaultBootstrapPeers()
	bootstrapAddrInfos := discovery.ParseBootstrapPeers(bootstrapPeers)

	var kadDHT *dht.IpfsDHT
	var err error

	if len(bootstrapAddrInfos) > 0 {
		kadDHT, err = dht.New(ctx, h,
			dht.Mode(dht.ModeServer),
			dht.BootstrapPeers(bootstrapAddrInfos...),
		)
	} else {
		// Fallback: DHT without bootstrap (will only work locally)
		kadDHT, err = dht.New(ctx, h, dht.Mode(dht.ModeServer))
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create DHT: %w", err)
	}

	return kadDHT, nil
}
