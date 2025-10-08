# P2P Chat - libp2p + Bubble Tea

A beautiful peer-to-peer chat application with automatic discovery.

## Quick Start

```bash
# Build
go build -o p2p-chat p2p.go

# Run
./p2p-chat

# Join a room (press Ctrl+J)
# Enter: "mychat"
# Start chatting!
```

## Features

✅ **Auto-Discovery** - No IP addresses needed!
- mDNS for local network (instant)
- DHT rooms for internet (enter a room name)
- Public bootstrap nodes (zero setup)

✅ **Beautiful TUI** - Bubble Tea interface with bright colors

✅ **IPv6** - Better P2P connectivity

## How It Works

1. **Same Network**: Automatically discovers peers via mDNS
2. **Internet**: Join a room name - bootstrap nodes help you find peers via DHT
3. **No Setup**: Uses free public IPFS bootstrap nodes

## Documentation

See `status/` folder for detailed docs:
- `status/README.md` - Full documentation
- `status/QUICKSTART.md` - Simple user guide
- `status/IMPLEMENTATION.md` - Technical details

## Bootstrap Nodes

Uses public IPFS bootstrap nodes (`bootstrap.libp2p.io`) - no custom infrastructure needed!

---

**Note**: Documentation in `status/` folder is excluded from git by default.
