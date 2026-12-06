package tui

import (
	"context"
	"strings"
	"testing"

	"Polymarket/internal/execution"
	"Polymarket/internal/storage"

	tea "charm.land/bubbletea/v2"
	"github.com/shopspring/decimal"
)

func TestLaunchpadAndDashboardRenderCleanly(t *testing.T) {
	store := storage.NewStore(t.TempDir())
	m := NewModel(context.Background(), store)
	m.width, m.height = 120, 32

	// Launchpad renders in Chinese by default.
	v1 := m.View()
	if !strings.Contains(v1.Content, "启动配置") {
		t.Fatalf("expected Chinese launchpad header, got:\n%s", v1.Content)
	}

	// Toggle language to English.
	m.toggleLang()
	m.frameValid = false
	v2 := m.View()
	if !strings.Contains(v2.Content, "LAUNCHPAD") {
		t.Fatalf("expected English launchpad header, got:\n%s", v2.Content)
	}

	// Switch to simulated dashboard view and verify both Logs and Trades tabs + Modals render cleanly.
	m.engineCfg = execution.EngineConfig{
		Mode: execution.ModeScanPaper,
		Risk: execution.RiskConfig{
			InitialCapital:   decimal.NewFromInt(50),
			MaxTradeUSD:      decimal.NewFromInt(15),
			MinEdgeBps:       decimal.NewFromInt(15),
			MaxDailyLoss:     decimal.NewFromInt(5),
			MaxOpenPositions: 5,
		},
	}
	m.engine = execution.NewEngine(m.engineCfg, store)
	m.snap = execution.EngineSnapshot{
		Mode:  execution.ModeScanPaper,
		Phase: "SCANNING",
		Portfolio: execution.PortfolioSnapshot{
			InitialCapital: decimal.NewFromInt(50),
			Cash:           decimal.NewFromInt(50),
		},
	}

	m.frameValid = false
	dash := m.View().Content
	if !strings.Contains(dash, "LIVE ARBITRAGE SCANNER") || !strings.Contains(dash, "MULTI-LEG BOOK") {
		t.Fatalf("dashboard missing expected panels:\n%s", dash)
	}

	// Toggle Trades tab and News/AI Intel tab via T key.
	_, _ = m.Update(tea.KeyPressMsg{Text: "t", Code: 't'})
	if m.bottomTab != 1 {
		t.Fatalf("expected first T key to switch to trades tab (1), got %d", m.bottomTab)
	}
	_ = m.View()
	_, _ = m.Update(tea.KeyPressMsg{Text: "t", Code: 't'})
	if m.bottomTab != 2 {
		t.Fatalf("expected second T key to switch to news/ai intel tab (2), got %d", m.bottomTab)
	}
	_ = m.View()

	// Open Search modal and Settings modal without panic.
	m.openSearchModal()
	m.frameValid = false
	if !strings.Contains(m.View().Content, "PURE-GO MARKET SEARCH") {
		t.Fatalf("expected search modal to render")
	}

	m.openSettingsModal()
	m.frameValid = false
	if !strings.Contains(m.View().Content, "HOT SETTINGS") {
		t.Fatalf("expected settings modal to render")
	}
}
