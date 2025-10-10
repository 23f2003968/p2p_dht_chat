# P2P Chat - Modular Architecture

## Overview

The P2P chat application has been refactored from a monolithic `p2p.go` file into a modular architecture with clear separation of concerns.

## Architecture

### Directory Structure

```
p2p/
├── main.go                      # Application entry point
├── internal/
│   ├── node/                    # P2P node core functionality
│   │   ├── node.go             # Node structure and methods
│   │   └── stream.go           # Stream handling and messaging
│   ├── discovery/               # Peer discovery mechanisms
│   │   ├── bootstrap.go        # DHT bootstrap functionality
│   │   ├── mdns.go             # Local network discovery (mDNS)
│   │   └── room.go             # Room-based peer discovery
│   ├── ui/                      # Bubble Tea UI components
│   │   ├── model.go            # UI model and update logic
│   │   ├── handlers.go         # Event handlers
│   │   └── render.go           # View rendering
│   └── config/                  # Configuration and initialization
│       └── config.go           # Host and DHT configuration
└── p2p.go.bak                  # Original monolithic file (backup)
```

## Module Descriptions

### 1. `internal/node/` - Node Management
- **node.go**: Core P2P node structure, getters, and peer management
- **stream.go**: Stream reading/writing and message handling

### 2. `internal/discovery/` - Peer Discovery
- **bootstrap.go**: DHT bootstrapping with IPFS nodes
- **mdns.go**: Local network peer discovery via multicast DNS
- **room.go**: Room-based peer discovery with **IP filtering** (see fixes below)

### 3. `internal/ui/` - User Interface
- **model.go**: Bubble Tea model and update loop
- **handlers.go**: User action handlers (join room, etc.)
- **render.go**: UI rendering and styling

### 4. `internal/config/` - Configuration
- **config.go**: Host and DHT initialization logic

## Key Improvements

### 1. **Modular Design**
Each module has a single responsibility, making the code:
- Easier to understand and maintain
- Testable in isolation
- Reusable across different applications

### 2. **Connection Issue Fix**

#### Problem Identified
The original code attempted to connect to peers using **all advertised addresses**, including:
- Private IPs (192.168.x.x, 10.x.x.x, 172.16.x.x-172.31.x.x)
- Loopback addresses (127.0.0.1)
- Link-local addresses (169.254.x.x)

When discovering peers through the DHT, the node would receive both public and private addresses. Attempting to connect to unreachable private IPs from the internet caused:
- Multiple failed connection attempts
- Delays before finding the correct public IP
- Confusing error messages

#### Solution Implemented
In `internal/discovery/room.go`, added **IP address filtering**:

```go
// Filter addresses to prefer public IPs
filteredAddrs := filterPublicAddrs(peerInfo.Addrs)

// filterPublicAddrs implementation:
// 1. Separates addresses into public and private
// 2. Checks if IP is private using isPrivateIP()
// 3. Returns public addresses if available
// 4. Falls back to private addresses for local networks
```

The `isPrivateIP()` function checks for:
- Loopback addresses
- Link-local addresses
- Private IPv4 ranges (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16)
- IPv6 link-local addresses

#### Benefits
- ✅ **Faster connections**: No time wasted on unreachable IPs
- ✅ **Fewer errors**: Only attempts connections to reachable addresses
- ✅ **Smart fallback**: Still works on local networks using private IPs
- ✅ **Better UX**: Cleaner system messages without failed connection spam

### 3. **Better Error Handling**
- Centralized message callback system
- Graceful degradation when bootstrap fails
- Clear system messages for connection states

### 4. **Improved Abstraction**
- `PeerConnectionHandler` interface allows different implementations
- Clean separation between discovery and connection logic
- Protocol ID properly typed as `protocol.ID`

## Building and Running

### Build
```bash
go build -o p2p-chat main.go
```

### Run
```bash
./p2p-chat
```

### Usage
1. **Ctrl+J**: Join a room
2. **Enter**: Send a message
3. **Ctrl+C**: Quit

## Technical Details

### Connection Flow
1. **Initialization**: Create host and DHT
2. **Bootstrap**: Connect to IPFS bootstrap nodes
3. **mDNS**: Discover local peers
4. **Room Join**: Announce presence and find peers
5. **IP Filtering**: Filter addresses before connection
6. **Stream Creation**: Establish bidirectional streams
7. **Message Exchange**: Send/receive chat messages

### DHT Bootstrap
- Uses public IPFS bootstrap nodes
- Operates in server mode for better connectivity
- Asynchronous bootstrapping to avoid blocking UI

### mDNS Discovery
- Discovers peers on the same local network
- Service name: "p2p-chat-mdns"
- Automatic connection to discovered peers

## Migration from Old Code

The original `p2p.go` has been backed up as `p2p.go.bak`. The new modular code:
- Maintains all original functionality
- Adds IP filtering for better connections
- Improves code organization
- No breaking changes to user experience

## Future Enhancements

Possible improvements:
- Add NAT traversal debugging
- Implement relay fallback for unreachable peers
- Add metrics and monitoring
- Create unit tests for each module
- Add configuration file support
- Implement peer reputation system
