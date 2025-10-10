package main

import (
	"context"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"p2p/internal/config"
	"p2p/internal/discovery"
	"p2p/internal/node"
	"p2p/internal/ui"
)

func main() {
	ctx := context.Background()

	// Create libp2p host
	h, err := config.CreateHost()
	if err != nil {
		fmt.Printf("Failed to create host: %v\n", err)
		os.Exit(1)
	}

	// Create DHT
	kadDHT, err := config.CreateDHT(ctx, h)
	if err != nil {
		fmt.Printf("Failed to create DHT: %v\n", err)
		os.Exit(1)
	}

	// Create P2P node
	n := node.New(h, ctx, kadDHT)

	// Send initial message
	n.SendSystemMessage("🚀 Node initialized - connecting to network...")

	// Setup mDNS for local discovery
	if err := discovery.SetupMDNS(h, n, "p2p-chat-mdns", node.ChatProtocol); err != nil {
		n.SendSystemMessage("⚠ mDNS local discovery not available")
	}

	// Bootstrap DHT asynchronously
	bootstrapPeers := discovery.DefaultBootstrapPeers()
	bootstrapAddrInfos := discovery.ParseBootstrapPeers(bootstrapPeers)
	discovery.BootstrapAsync(ctx, h, kadDHT, bootstrapAddrInfos, n.SendSystemMessage)

	// Start UI
	p := tea.NewProgram(
		ui.InitialModel(n),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v\n", err)
		os.Exit(1)
	}
}
