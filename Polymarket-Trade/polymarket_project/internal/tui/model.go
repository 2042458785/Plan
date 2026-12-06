package tui

import (
	"context"
	"time"

	"Polymarket/internal/execution"
	"Polymarket/internal/polymarket"
	"Polymarket/internal/storage"

	tea "charm.land/bubbletea/v2"
)

const uiRefreshInterval = 100 * time.Millisecond

type tickMsg time.Time
type snapMsg execution.EngineSnapshot

func nextTick() tea.Cmd {
	return tea.Tick(uiRefreshInterval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Model is the Bubble Tea v2 root TUI model with 100ms throttled partial rendering.
type Model struct {
	ctx           context.Context
	store         *storage.Store
	gamma         *polymarket.GammaClient
	lp            launchpad
	engine        *execution.Engine
	engineCancel  context.CancelFunc
	engineCfg     execution.EngineConfig
	snap          execution.EngineSnapshot
	pendingSnap   *execution.EngineSnapshot
	width, height int
	selectedOpp   int
	selectedLeg   int
	focusPane   int // 0=scanner, 1=book, 2=logs/trades/intel
	bottomTab   int // 0=logs, 1=trades, 2=news/ai/feeds
	activeModal modalKind
	search        searchModal
	settings      settingsModal
	cachedFrame   tea.View
	frameValid    bool
}

func NewModel(ctx context.Context, store *storage.Store) *Model {
	cfg := store.LoadConfig()
	return &Model{
		ctx:    ctx,
		store:  store,
		gamma:  polymarket.NewGammaClient(),
		lp:     newLaunchpad(cfg),
		width:  120,
		height: 32,
	}
}

func (m *Model) Close() {
	if m.engineCancel != nil {
		m.engineCancel()
	}
}

func (m *Model) Init() tea.Cmd {
	return nextTick()
}

func (m *Model) listenEngine() tea.Cmd {
	eng := m.engine
	ctx := m.ctx
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return tea.QuitMsg{}
		case s := <-eng.Views():
			return snapMsg(s)
		}
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case snapMsg:
		cp := execution.EngineSnapshot(msg)
		m.pendingSnap = &cp
		return m, m.listenEngine()

	case tickMsg:
		if m.pendingSnap != nil {
			m.snap = *m.pendingSnap
			m.pendingSnap = nil
			m.frameValid = false
		} else if !m.snap.CooldownUntil.IsZero() && time.Now().Before(m.snap.CooldownUntil) {
			m.frameValid = false
		}
		return m, nextTick()

	case tea.MouseMsg:
		return m, nil
	}

	m.frameValid = false
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case searchDoneMsg:
		m.search.loading = false
		if msg.err != nil {
			m.search.err = msg.err.Error()
		} else {
			m.search.events = msg.events
			if len(msg.events) > 0 {
				m.search.pane = 1
			}
		}
		return m, nil

	case tea.PasteMsg:
		if m.activeModal == modalSearch && m.search.pane == 0 {
			m.search.query += msg.Content
		} else if m.engine == nil {
			if target := m.lp.textTarget(); target != nil {
				m.lp.appendText(target, msg.Content)
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		m.Close()
		return m, tea.Quit
	}

	// Active modal intercepts keys first.
	if m.activeModal == modalSearch {
		return m, m.handleSearchKey(msg)
	}
	if m.activeModal == modalSettings {
		m.handleSettingsKey(msg)
		return m, nil
	}

	// Launchpad state (before session starts).
	if m.engine == nil {
		switch k {
		case "esc":
			return m, tea.Quit
		case "ctrl+f":
			m.openSearchModal()
			return m, nil
		case "l", "L":
			if m.lp.textTarget() == nil {
				m.toggleLang()
				return m, nil
			}
		case "enter":
			cfg, err := m.lp.buildEngineConfig()
			if err != nil {
				m.lp.errMsg = err.Error()
				return m, nil
			}
			_ = m.store.SaveConfig(m.lp.toUserConfig())
			m.engineCfg = cfg
			engCtx, cancel := context.WithCancel(m.ctx)
			m.engineCancel = cancel
			m.engine = execution.NewEngine(cfg, m.store)
			go m.engine.Run(engCtx)
			return m, m.listenEngine()
		}
		m.lp.handleKey(msg)
		return m, nil
	}

	// Live Dashboard keybindings.
	switch k {
	case "q", "Q":
		m.Close()
		return m, tea.Quit
	case "p", "P":
		m.engine.TogglePause()
	case "r", "R":
		m.engine.Reconnect()
	case "l", "L":
		m.toggleLang()
	case "t", "T":
		m.bottomTab = (m.bottomTab + 1) % 3
	case "ctrl+f", "/":
		m.openSearchModal()
	case "s", "S":
		m.openSettingsModal()
	case "tab":
		m.focusPane = (m.focusPane + 1) % 3
	case "up":
		if m.selectedOpp > 0 {
			m.selectedOpp--
			m.selectedLeg = 0
		}
	case "down":
		if m.selectedOpp < len(m.snap.Scan.Opportunities)-1 {
			m.selectedOpp++
			m.selectedLeg = 0
		}
	case "left":
		if m.selectedLeg > 0 {
			m.selectedLeg--
		}
	case "right":
		if m.selectedOpp < len(m.snap.Scan.Opportunities) {
			legs := len(m.snap.Scan.Opportunities[m.selectedOpp].Legs)
			if m.selectedLeg < legs-1 {
				m.selectedLeg++
			}
		}
	}
	return m, nil
}

func (m *Model) toggleLang() {
	if m.lp.lang == LangZH {
		m.lp.lang = LangEN
	} else {
		m.lp.lang = LangZH
	}
	_ = m.store.SaveConfig(m.lp.toUserConfig())
}

func (m *Model) View() tea.View {
	if m.frameValid {
		return m.cachedFrame
	}
	var content string
	switch {
	case m.activeModal == modalSearch:
		content = m.renderSearchModal()
	case m.activeModal == modalSettings:
		content = m.renderSettingsModal()
	case m.engine == nil:
		content = m.lp.render(m.width, m.height)
	default:
		content = m.renderDashboard()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.BackgroundColor = styleScreen.GetBackground()
	v.ForegroundColor = styleText.GetForeground()
	v.MouseMode = tea.MouseModeNone
	m.cachedFrame = v
	m.frameValid = true
	return v
}
