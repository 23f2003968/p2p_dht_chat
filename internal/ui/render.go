package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"p2p/internal/node"
)

func renderMessages(messages []node.Message) string {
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

	for _, msg := range messages {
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

func (m Model) View() string {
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
	if m.room != "" {
		sb.WriteString(labelStyle.Render("🏠 Room: "))
		sb.WriteString(valueStyle.Render(m.room))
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
