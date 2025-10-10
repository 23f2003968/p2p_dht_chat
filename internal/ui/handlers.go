package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"p2p/internal/discovery"
	"p2p/internal/node"
)

func handleJoinRoom(m *Model, roomName string) tea.Cmd {
	err := discovery.JoinRoom(
		m.node.GetContext(),
		m.node,
		m.node.GetRoutingDiscovery(),
		roomName,
		node.ChatProtocol,
	)
	if err != nil {
		m.err = err
		return nil
	}
	m.room = roomName
	return nil
}
