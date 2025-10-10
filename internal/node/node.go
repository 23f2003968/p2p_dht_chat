package node

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	drouting "github.com/libp2p/go-libp2p/p2p/discovery/routing"
)

const ChatProtocol = "/p2p-chat/1.0.0"

type Message struct {
	From      string
	Content   string
	Timestamp time.Time
	IsSelf    bool
}

type P2PNode struct {
	host             host.Host
	ctx              context.Context
	messages         chan Message
	mu               sync.RWMutex
	peers            map[peer.ID]network.Stream
	dht              *dht.IpfsDHT
	routingDiscovery *drouting.RoutingDiscovery
}

func New(h host.Host, ctx context.Context, kadDHT *dht.IpfsDHT) *P2PNode {
	node := &P2PNode{
		host:             h,
		ctx:              ctx,
		messages:         make(chan Message, 100),
		peers:            make(map[peer.ID]network.Stream),
		dht:              kadDHT,
		routingDiscovery: drouting.NewRoutingDiscovery(kadDHT),
	}

	h.SetStreamHandler(ChatProtocol, node.handleStream)
	return node
}

func (n *P2PNode) GetHost() host.Host {
	return n.host
}

func (n *P2PNode) GetContext() context.Context {
	return n.ctx
}

func (n *P2PNode) GetDHT() *dht.IpfsDHT {
	return n.dht
}

func (n *P2PNode) GetMessages() chan Message {
	return n.messages
}

func (n *P2PNode) GetRoutingDiscovery() *drouting.RoutingDiscovery {
	return n.routingDiscovery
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

func (n *P2PNode) GetAddresses() []string {
	var addrs []string

	for _, addr := range n.host.Addrs() {
		fullAddr := fmt.Sprintf("%s/p2p/%s", addr, n.host.ID())
		addrs = append(addrs, fullAddr)
	}

	return addrs
}

// handleStream handles INCOMING streams
func (n *P2PNode) handleStream(s network.Stream) {
	remotePeer := s.Conn().RemotePeer()

	n.mu.Lock()
	n.peers[remotePeer] = s
	n.mu.Unlock()

	n.messages <- Message{
		From:      "System",
		Content:   fmt.Sprintf("✓ Connected to %s (incoming)", remotePeer.String()),
		Timestamp: time.Now(),
		IsSelf:    false,
	}

	go n.ReadFromStream(s)
}

func (n *P2PNode) IsPeerConnected(peerID peer.ID) bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	_, connected := n.peers[peerID]
	return connected
}

func (n *P2PNode) AddPeer(peerID peer.ID, stream network.Stream) {
	n.mu.Lock()
	n.peers[peerID] = stream
	n.mu.Unlock()
}

func (n *P2PNode) RemovePeer(peerID peer.ID) {
	n.mu.Lock()
	delete(n.peers, peerID)
	n.mu.Unlock()
}

func (n *P2PNode) SendSystemMessage(content string) {
	n.messages <- Message{
		From:      "System",
		Content:   content,
		Timestamp: time.Now(),
		IsSelf:    false,
	}
}
