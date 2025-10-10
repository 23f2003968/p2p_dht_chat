# Module Dependency Graph

## Visual Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                           main.go                               │
│                     (Application Entry)                         │
└────────┬──────────┬──────────┬──────────┬──────────────────────┘
         │          │          │          │
         ▼          ▼          ▼          ▼
    ┌────────┐ ┌──────────┐ ┌──────┐ ┌──────────┐
    │ config │ │discovery │ │ node │ │    ui    │
    └────┬───┘ └─────┬────┘ └───┬──┘ └────┬─────┘
         │           │           │         │
         │           │           │         │
         ▼           ▼           ▼         ▼
    ┌────────────────────────────────────────┐
    │         External Dependencies          │
    │  • libp2p (networking)                 │
    │  • bubble tea (UI)                     │
    │  • kad-dht (distributed hash table)    │
    └────────────────────────────────────────┘
```

## Detailed Module Relationships

```
main.go
  │
  ├─── config.CreateHost()
  │      └─── returns: host.Host
  │
  ├─── config.CreateDHT(ctx, host)
  │      └─── returns: *dht.IpfsDHT
  │
  ├─── node.New(host, ctx, dht)
  │      └─── returns: *node.P2PNode
  │
  ├─── discovery.SetupMDNS(host, node, ...)
  │      └─── initializes local peer discovery
  │
  ├─── discovery.BootstrapAsync(ctx, host, dht, ...)
  │      └─── connects to bootstrap nodes
  │
  └─── ui.InitialModel(node)
         └─── returns: ui.Model
              └─── tea.NewProgram(model)
```

## Component Interaction Flow

### 1. Initialization Phase
```
[main.go]
    │
    ├─> [config] Create libp2p host on IPv6:8080
    │
    ├─> [config] Create DHT with bootstrap peers
    │
    └─> [node] Initialize P2PNode
         ├─> Set stream handler
         ├─> Create message channel
         └─> Setup peer tracking
```

### 2. Discovery Phase
```
[main.go]
    │
    ├─> [discovery/mdns] Setup local network discovery
    │    └─> Finds peers on same LAN
    │
    └─> [discovery/bootstrap] Connect to IPFS network
         └─> Async: Connect to bootstrap nodes
```

### 3. Runtime Phase
```
[ui] User presses Ctrl+J
  │
  └─> [ui/handlers] handleJoinRoom()
       │
       └─> [discovery/room] JoinRoom()
            ├─> Advertise to DHT
            ├─> Find peers in room
            ├─> Filter IP addresses ★
            ├─> Connect to peers
            └─> [node] Create streams
```

### 4. Messaging Phase
```
[ui] User types message and presses Enter
  │
  └─> [node/stream] SendMessage()
       ├─> Get all connected peers
       ├─> Write to each stream
       └─> Add to message history
            │
            └─> [ui] Display in viewport
```

## Data Flow

### Message Flow (Incoming)
```
Network Stream
  │
  └─> [node/stream] ReadFromStream()
       │
       └─> [node] messages channel
            │
            └─> [ui] waitForMessages()
                 │
                 └─> [ui/render] Display message
```

### Message Flow (Outgoing)
```
[ui] User input
  │
  └─> [node/stream] SendMessage()
       │
       ├─> Write to peer streams
       │
       └─> [node] messages channel (echo)
            │
            └─> [ui] Display in viewport
```

## Interface Contracts

### PeerConnectionHandler Interface
```
Implemented by: node.P2PNode
Used by: discovery.mdns, discovery.room

Methods:
  - GetHost() host.Host
  - GetContext() context.Context
  - IsPeerConnected(peer.ID) bool
  - AddPeer(peer.ID, network.Stream)
  - SendSystemMessage(string)
  - ReadFromStream(network.Stream)
```

### Node Public API
```
Exposed to UI and Discovery:
  - GetMessages() chan Message
  - GetPeerID() string
  - GetPeerCount() int
  - GetPeers() []string
  - GetAddresses() []string
  - GetRoutingDiscovery() *drouting.RoutingDiscovery
  - SendMessage(text string) error
```

## Critical Path: Peer Connection

```
1. [discovery/room] JoinRoom(roomName)
    │
    ├─> Advertise ourselves
    │    └─> DHT: "I'm in room X"
    │
    └─> Find peers
         │
         ▼
2. [discovery/room] Receive peer info from DHT
    │
    ├─> peerInfo.Addrs = [private IPs, public IPs]
    │
    └─> ★ filterPublicAddrs(peerInfo.Addrs)
         │
         ├─> Separate public vs private
         ├─> Prefer public addresses
         └─> Fallback to private if needed
              │
              ▼
3. [libp2p] host.Connect(filteredPeerInfo)
    │
    └─> Connects to reachable address
         │
         ▼
4. [node] host.NewStream(peerID, ChatProtocol)
    │
    ├─> Create bidirectional stream
    └─> AddPeer(peerID, stream)
         │
         ▼
5. [node/stream] ReadFromStream(stream)
    │
    └─> Continuously read messages
         │
         └─> Forward to messages channel
```

## IP Filtering Logic (Key Innovation)

```
filterPublicAddrs(addresses)
    │
    ├─> For each address:
    │    │
    │    ├─> Extract IP (IPv4 or IPv6)
    │    │
    │    ├─> isPrivateIP(ip)?
    │    │    │
    │    │    ├─> YES: Add to privateAddrs[]
    │    │    └─> NO:  Add to publicAddrs[]
    │    │
    │
    └─> Return:
         │
         ├─> publicAddrs if not empty  ← Prefer these
         └─> privateAddrs otherwise    ← LAN fallback

isPrivateIP(ip)
    │
    ├─> IsLoopback? (127.x.x.x, ::1)
    ├─> IsLinkLocal? (169.254.x.x, fe80::/10)
    ├─> In 10.0.0.0/8?
    ├─> In 172.16.0.0/12?
    ├─> In 192.168.0.0/16?
    │
    └─> Return: true if any match
```

## Module Independence

### Can be tested independently:
- ✅ **config**: Mock host/DHT creation
- ✅ **node**: Mock streams and peers
- ✅ **discovery**: Mock PeerConnectionHandler
- ✅ **ui**: Mock node methods

### Dependencies:
- **config** → libp2p, kad-dht
- **node** → libp2p, config
- **discovery** → libp2p, node (via interface)
- **ui** → bubble tea, node
- **main** → All modules

## Thread Safety

### Concurrent Operations:
```
┌─────────────────────────────────────┐
│ Main Goroutine: UI Event Loop      │
└─────────────────────────────────────┘

┌─────────────────────────────────────┐
│ Discovery Goroutines:               │
│  • Bootstrap DHT                    │
│  • Find peers in room               │
│  • mDNS discovery                   │
└─────────────────────────────────────┘

┌─────────────────────────────────────┐
│ Per-Peer Goroutines:                │
│  • ReadFromStream (each peer)       │
└─────────────────────────────────────┘

         All synchronized via:
         • sync.RWMutex (peers map)
         • channels (messages)
```

## Configuration Flow

```
[config/config.go]
    │
    ├─> CreateHost()
    │    ├─> Listen on /ip6/::/tcp/8080
    │    └─> Enable hole punching
    │
    └─> CreateDHT()
         ├─> Get bootstrap peers
         ├─> Parse to AddrInfo
         └─> Create DHT in server mode
```

## Summary

The modular architecture provides:
- **Clear boundaries** between components
- **Interface-based** communication
- **Single responsibility** for each module
- **Easy testing** and mocking
- **Concurrent-safe** operations
- **Optimized connections** via IP filtering

Key innovation: **IP address filtering** at the discovery layer prevents connection attempts to unreachable addresses, resulting in faster peer connections and better user experience.
