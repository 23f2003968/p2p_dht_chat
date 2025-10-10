package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"p2p/internal/node"
)

type Model struct {
	node      *node.P2PNode
	viewport  viewport.Model
	textarea  textarea.Model
	messages  []node.Message
	err       error
	ready     bool
	width     int
	height    int
	joinMode  bool
	joinInput string
	room      string
}

type msgReceived node.Message
type errMsg struct{ err error }

func (e errMsg) Error() string { return e.err.Error() }

func InitialModel(n *node.P2PNode) Model {
	ta := textarea.New()
	ta.Placeholder = "Type a message..."
	ta.Focus()
	ta.CharLimit = 500
	ta.SetWidth(80)
	ta.SetHeight(3)
	ta.ShowLineNumbers = false

	vp := viewport.New(80, 20)
	vp.SetContent("")

	return Model{
		node:     n,
		textarea: ta,
		viewport: vp,
		messages: []node.Message{},
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		waitForMessages(m.node.GetMessages()),
	)
}

func waitForMessages(msgChan chan node.Message) tea.Cmd {
	return func() tea.Msg {
		return msgReceived(<-msgChan)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
					cmd := handleJoinRoom(&m, m.joinInput)
					m.joinMode = false
					m.joinInput = ""
					return m, cmd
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
		m.messages = append(m.messages, node.Message(msg))
		m.viewport.SetContent(renderMessages(m.messages))
		m.viewport.GotoBottom()
		return m, waitForMessages(m.node.GetMessages())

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

func (m Model) GetCurrentRoom() string {
	return m.room
}
