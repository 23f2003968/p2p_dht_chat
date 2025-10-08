package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	drouting "github.com/libp2p/go-libp2p/p2p/discovery/routing"
	dutil "github.com/libp2p/go-libp2p/p2p/discovery/util"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
	"github.com/multiformats/go-multiaddr"
)

const ChatProtocol = "/p2p-chat/1.0.0"

type Message struct {
	From      string
	Content   string
	Timestamp time.Time
	IsSelf    bool
}

type P2PNode struct {
	host            host.Host
	ctx             context.Context
	messages        chan Message
	mu              sync.RWMutex
	peers           map[peer.ID]bool
	dht             *dht.IpfsDHT
	routingDiscovery *drouting.RoutingDiscovery
}

// discoveryNotifee implements mdns.Notifee for local network discovery
type discoveryNotifee struct {
	node *P2PNode
}

func (n *discoveryNotifee) HandlePeerFound(pi peer.AddrInfo) {
	// Don't connect to ourselves
	if pi.ID == n.node.host.ID() {
		return
	}

	n.node.mu.Lock()
	alreadyConnected := n.node.peers[pi.ID]
	n.node.mu.Unlock()

	// Skip if already connected
	if alreadyConnected {
		return
	}

	// Try to connect
	if err := n.node.host.Connect(n.node.ctx, pi); err != nil {
		return
	}

	// Create stream - this will trigger handleStream which adds to peers map
	_, err := n.node.host.NewStream(n.node.ctx, pi.ID, ChatProtocol)
	if err != nil {
		return
	}

	n.node.messages <- Message{
		From:      "System",
		Content:   fmt.Sprintf("Auto-discovered peer on LAN: %s", pi.ID.String()),
		Timestamp: time.Now(),
		IsSelf:    false,
	}
}

func NewP2PNode(ctx context.Context) (*P2PNode, error) {
	// Create IPv6 multiaddr to listen on port 0 (random available port)
	maddr, err := multiaddr.NewMultiaddr("/ip6/::/tcp/0")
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

	node := &P2PNode{
		host:     h,
		ctx:      ctx,
		messages: make(chan Message, 100),
		peers:    make(map[peer.ID]bool),
	}

	h.SetStreamHandler(ChatProtocol, node.handleStream)

	// Public IPFS bootstrap nodes (maintained by Protocol Labs)
	bootstrapPeers := []string{
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmNnooDu7bfjPFoTZYxMNLWUQJyrVwtbZg5gBMjTezGAJN",
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmQCU2EcMqAqQPR2i9bChDtGNJchTbq5TbXJJ16u19uLTa",
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmbLHAnMoJPWSCR5Zhtx6BHJX9KiKNN6tpvbUcqanj75Nb",
		"/dnsaddr/bootstrap.libp2p.io/p2p/QmcZf59bWwK5XFi76CZX8cbJ4BhTzzA3gU1ZjYZcYW3dwt",
	}

	// Convert bootstrap peer strings to AddrInfo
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

	// Initialize DHT with bootstrap peers
	var kadDHT *dht.IpfsDHT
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
	node.dht = kadDHT

	// Bootstrap the DHT asynchronously
	go func() {
		if err := kadDHT.Bootstrap(ctx); err != nil {
			node.messages <- Message{
				From:      "System",
				Content:   "⚠ DHT bootstrap failed - only local discovery available",
				Timestamp: time.Now(),
				IsSelf:    false,
			}
			return
		}

		// Try to connect to bootstrap peers
		connectedCount := 0
		for _, peerInfo := range bootstrapAddrInfos {
			if err := h.Connect(ctx, peerInfo); err == nil {
				connectedCount++
			}
		}

		if connectedCount > 0 {
			node.messages <- Message{
				From:      "System",
				Content:   fmt.Sprintf("✓ Connected to %d bootstrap nodes - internet discovery enabled", connectedCount),
				Timestamp: time.Now(),
				IsSelf:    false,
			}
		} else {
			node.messages <- Message{
				From:      "System",
				Content:   "⚠ No bootstrap nodes reachable - only local discovery available",
				Timestamp: time.Now(),
				IsSelf:    false,
			}
		}
	}()

	// Setup routing discovery
	node.routingDiscovery = drouting.NewRoutingDiscovery(kadDHT)

	// Setup mDNS for local peer discovery
	mdnsService := mdns.NewMdnsService(h, "p2p-chat-mdns", &discoveryNotifee{node: node})
	if err := mdnsService.Start(); err != nil {
		node.messages <- Message{
			From:      "System",
			Content:   "⚠ mDNS local discovery not available",
			Timestamp: time.Now(),
			IsSelf:    false,
		}
	} else {
		node.messages <- Message{
			From:      "System",
			Content:   "✓ Local network discovery (mDNS) enabled",
			Timestamp: time.Now(),
			IsSelf:    false,
		}
	}

	node.messages <- Message{
		From:      "System",
		Content:   "🚀 Node initialized - connecting to network...",
		Timestamp: time.Now(),
		IsSelf:    false,
	}

	return node, nil
}

func (n *P2PNode) handleStream(s network.Stream) {
	remotePeer := s.Conn().RemotePeer()
	n.mu.Lock()
	n.peers[remotePeer] = true
	n.mu.Unlock()

	n.messages <- Message{
		From:      "System",
		Content:   fmt.Sprintf("✓ Connected to %s", remotePeer.String()),
		Timestamp: time.Now(),
		IsSelf:    false,
	}

	go func() {
		defer func() {
			s.Close()
			n.mu.Lock()
			delete(n.peers, remotePeer)
			n.mu.Unlock()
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
	}()
}

// JoinRoom announces presence and discovers peers in a room
func (n *P2PNode) JoinRoom(roomName string) error {
	// Announce ourselves in this room
	go func() {
		n.messages <- Message{
			From:      "System",
			Content:   fmt.Sprintf("📢 Announcing in room '%s'...", roomName),
			Timestamp: time.Now(),
			IsSelf:    false,
		}

		dutil.Advertise(n.ctx, n.routingDiscovery, roomName)

		n.messages <- Message{
			From:      "System",
			Content:   fmt.Sprintf("✓ Announced! Searching for peers in '%s'...", roomName),
			Timestamp: time.Now(),
			IsSelf:    false,
		}
	}()

	// Discover peers in this room
	go func() {
		// Wait a bit for announcement to propagate
		time.Sleep(2 * time.Second)

		peerChan, err := n.routingDiscovery.FindPeers(n.ctx, roomName)
		if err != nil {
			n.messages <- Message{
				From:      "System",
				Content:   fmt.Sprintf("⚠ Failed to search for peers: %v", err),
				Timestamp: time.Now(),
				IsSelf:    false,
			}
			return
		}

		connectedCount := 0
		for peerInfo := range peerChan {
			if peerInfo.ID == n.host.ID() {
				continue
			}

			n.mu.Lock()
			alreadyConnected := n.peers[peerInfo.ID]
			n.mu.Unlock()

			if alreadyConnected {
				continue
			}

			if err := n.host.Connect(n.ctx, peerInfo); err != nil {
				continue
			}

			// Create stream - handleStream will track the peer
			_, err := n.host.NewStream(n.ctx, peerInfo.ID, ChatProtocol)
			if err != nil {
				continue
			}

			connectedCount++
			// Note: handleStream will send the connection message with full ID
		}

		if connectedCount == 0 {
			n.messages <- Message{
				From:      "System",
				Content:   "Waiting for peers to join the room...",
				Timestamp: time.Now(),
				IsSelf:    false,
			}
		}
	}()

	return nil
}

// Connect to a peer via multiaddr (manual connection)
func (n *P2PNode) Connect(addr string) error {
	remoteAddr, err := multiaddr.NewMultiaddr(addr)
	if err != nil {
		return fmt.Errorf("invalid multiaddr: %w", err)
	}

	peerinfo, err := peer.AddrInfoFromP2pAddr(remoteAddr)
	if err != nil {
		return fmt.Errorf("failed to parse peer info: %w", err)
	}

	if err := n.host.Connect(n.ctx, *peerinfo); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}

	_, err = n.host.NewStream(n.ctx, peerinfo.ID, ChatProtocol)
	if err != nil {
		return fmt.Errorf("failed to create stream: %w", err)
	}

	return nil
}

func (n *P2PNode) SendMessage(text string) error {
	n.mu.RLock()
	peerCount := len(n.peers)
	peersCopy := make([]peer.ID, 0, peerCount)
	for peerID := range n.peers {
		peersCopy = append(peersCopy, peerID)
	}
	n.mu.RUnlock()

	if peerCount == 0 {
		return fmt.Errorf("no connected peers (join a room with Ctrl+J or wait for local discovery)")
	}

	successCount := 0
	for _, peerID := range peersCopy {
		stream, err := n.host.NewStream(n.ctx, peerID, ChatProtocol)
		if err != nil {
			continue
		}
		_, err = stream.Write([]byte(text + "\n"))
		stream.Close()
		if err == nil {
			successCount++
		}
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

func (n *P2PNode) GetAddresses() []string {
	var addrs []string
	
	for _, addr := range n.host.Addrs() {
		// Only include IPv6 addresses since we're listening on IPv6 only
		if strings.Contains(addr.String(), "/ip6/") {
			fullAddr := fmt.Sprintf("%s/p2p/%s", addr, n.host.ID())
			addrs = append(addrs, fullAddr)
		}
	}
	
	return addrs
}

func (n *P2PNode) GetPeerID() string {
	return n.host.ID().String()
}

func (n *P2PNode) GetPeerCount() int {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return len(n.peers)
}

func (n *P2PNode) GetPeers() []string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	
	peers := make([]string, 0, len(n.peers))
	for peerID := range n.peers {
		peers = append(peers, peerID.String())
	}
	return peers
}

type model struct {
	node         *P2PNode
	viewport     viewport.Model
	textarea     textarea.Model
	messages     []Message
	err          error
	ready        bool
	width        int
	height       int
	joinMode     bool
	joinInput    string
	currentRoom  string
}

type msgReceived Message
type errMsg struct{ err error }

func (e errMsg) Error() string { return e.err.Error() }

func initialModel(node *P2PNode) model {
	ta := textarea.New()
	ta.Placeholder = "Type a message..."
	ta.Focus()
	ta.CharLimit = 500
	ta.SetWidth(80)
	ta.SetHeight(3)
	ta.ShowLineNumbers = false

	vp := viewport.New(80, 20)
	vp.SetContent("")

	return model{
		node:     node,
		textarea: ta,
		viewport: vp,
		messages: []Message{},
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		waitForMessages(m.node.messages),
	)
}

func waitForMessages(msgChan chan Message) tea.Cmd {
	return func() tea.Msg {
		return msgReceived(<-msgChan)
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.joinMode {
			switch msg.Type {
			case tea.KeyEsc:
				m.joinMode = false
				m.joinInput = ""
			case tea.KeyEnter:
				if m.joinInput != "" {
					err := m.node.JoinRoom(m.joinInput)
					if err != nil {
						m.err = err
					} else {
						m.currentRoom = m.joinInput
					}
					m.joinMode = false
					m.joinInput = ""
				}
			case tea.KeyBackspace:
				if len(m.joinInput) > 0 {
					m.joinInput = m.joinInput[:len(m.joinInput)-1]
				}
			default:
				if msg.Type == tea.KeyRunes {
					m.joinInput += string(msg.Runes)
				}
			}
			return m, nil
		}

		switch msg.Type {
		case tea.KeyCtrlC:
			return m, tea.Quit
		case tea.KeyCtrlJ:
			m.joinMode = true
			m.joinInput = ""
			return m, nil
		case tea.KeyEnter:
			text := strings.TrimSpace(m.textarea.Value())
			if text != "" {
				err := m.node.SendMessage(text)
				if err != nil {
					m.err = err
				}
				m.textarea.Reset()
			}
			return m, nil
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		headerHeight := 8
		footerHeight := 5
		m.viewport.Width = msg.Width - 2
		m.viewport.Height = msg.Height - headerHeight - footerHeight
		m.textarea.SetWidth(msg.Width - 4)

		if !m.ready {
			m.ready = true
		}

	case msgReceived:
		m.messages = append(m.messages, Message(msg))
		m.viewport.SetContent(m.renderMessages())
		m.viewport.GotoBottom()
		return m, waitForMessages(m.node.messages)

	case errMsg:
		m.err = msg.err
		return m, nil
	}

	m.textarea, cmd = m.textarea.Update(msg)
	cmds = append(cmds, cmd)

	m.viewport, cmd = m.viewport.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m model) renderMessages() string {
	var sb strings.Builder

	selfStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00D7FF")).
		Bold(true)

	selfContentStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF"))

	peerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FF87FF")).
		Bold(true)

	peerContentStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#E6E6E6"))

	systemStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00FF87")).
		Bold(true)

	timeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#8A8A8A"))

	for _, msg := range m.messages {
		timestamp := msg.Timestamp.Format("15:04:05")
		
		if msg.From == "System" {
			sb.WriteString(timeStyle.Render(fmt.Sprintf("[%s] ", timestamp)))
			sb.WriteString(systemStyle.Render("● " + msg.Content))
		} else if msg.IsSelf {
			sb.WriteString(timeStyle.Render(fmt.Sprintf("[%s] ", timestamp)))
			sb.WriteString(selfStyle.Render(msg.From + ": "))
			sb.WriteString(selfContentStyle.Render(msg.Content))
		} else {
			sb.WriteString(timeStyle.Render(fmt.Sprintf("[%s] ", timestamp)))
			sb.WriteString(peerStyle.Render(msg.From + ": "))
			sb.WriteString(peerContentStyle.Render(msg.Content))
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

func (m model) View() string {
	if !m.ready {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00D7FF")).
			Bold(true).
			Render("⚡ Initializing P2P Node...")
	}

	// Styles
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(lipgloss.Color("#5F00FF")).
		Padding(0, 2).
		MarginBottom(1)

	labelStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00D7FF")).
		Bold(true)

	valueStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF"))

	errorStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FF5F5F")).
		Background(lipgloss.Color("#3A0000")).
		Bold(true).
		Padding(0, 1)

	helpStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFD700")).
		Bold(true)

	dividerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#5F5F87"))

	promptStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00FF87")).
		Bold(true)

	inputStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(lipgloss.Color("#1C1C1C")).
		Padding(0, 1)

	var sb strings.Builder

	// Title
	sb.WriteString(titleStyle.Render("🌐 P2P CHAT APPLICATION"))
	sb.WriteString("\n\n")

	// Peer ID (full)
	peerID := m.node.GetPeerID()
	sb.WriteString(labelStyle.Render("📍 Peer ID: "))
	sb.WriteString(valueStyle.Render(peerID))
	sb.WriteString("\n")
	
	// Connected Peers Count
	peerCount := m.node.GetPeerCount()
	sb.WriteString(labelStyle.Render("👥 Connected: "))
	if peerCount == 0 {
		sb.WriteString(valueStyle.Render("0 peers"))
	} else {
		sb.WriteString(valueStyle.Render(fmt.Sprintf("%d peer(s)", peerCount)))
	}
	sb.WriteString("\n")
	
	// Current Room
	if m.currentRoom != "" {
		sb.WriteString(labelStyle.Render("🏠 Room: "))
		sb.WriteString(valueStyle.Render(m.currentRoom))
		sb.WriteString("\n")
	}

	// Divider
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", m.width)))
	sb.WriteString("\n")

	// Help text
	sb.WriteString(helpStyle.Render("⌨  Ctrl+J"))
	sb.WriteString(valueStyle.Render(": Join Room  "))
	sb.WriteString(helpStyle.Render("Enter"))
	sb.WriteString(valueStyle.Render(": Send  "))
	sb.WriteString(helpStyle.Render("Ctrl+C"))
	sb.WriteString(valueStyle.Render(": Quit"))
	sb.WriteString("\n")

	// Divider
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", m.width)))
	sb.WriteString("\n\n")

	// Error display
	if m.err != nil {
		sb.WriteString(errorStyle.Render(fmt.Sprintf("⚠ ERROR: %s", m.err)))
		sb.WriteString("\n\n")
	}

	// Messages viewport
	sb.WriteString(m.viewport.View())
	sb.WriteString("\n\n")

	// Divider
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", m.width)))
	sb.WriteString("\n")

	// Input area
	if m.joinMode {
		sb.WriteString(promptStyle.Render("🚪 Enter room name"))
		sb.WriteString(valueStyle.Render(" (e.g., 'mychat', 'friends', etc.) - Press "))
		sb.WriteString(helpStyle.Render("Esc"))
		sb.WriteString(valueStyle.Render(" to cancel:"))
		sb.WriteString("\n")
		sb.WriteString(inputStyle.Render(m.joinInput + "▊"))
	} else {
		sb.WriteString(promptStyle.Render("💬 Your Message:"))
		sb.WriteString("\n")
		sb.WriteString(m.textarea.View())
	}

	return sb.String()
}

func main() {
	ctx := context.Background()

	node, err := NewP2PNode(ctx)
	if err != nil {
		fmt.Printf("Failed to create node: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(
		initialModel(node),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v\n", err)
		os.Exit(1)
	}
}
