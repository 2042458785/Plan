package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"Polymarket/src/pkg/papermcp"
	"Polymarket/src/service/taker"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"
)

func TestRuntimeMarketSelectionRemainsReadOnly(t *testing.T) {
	m := model{ctx: context.Background(), form: newSetup(), session: &session{}}
	m.form.mode, m.form.a, m.form.b = livePaper, "strategy-a", "strategy-b"
	m.openCatalog()
	m.catalog.pane = 2
	m.catalog.events = []catalogEvent{{Markets: []catalogMarket{{Slug: "preview-market", Label: "Preview"}}}}
	cmd := m.catalogKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	defer m.clearPreview()
	if cmd == nil || m.preview == nil || m.preview.market.Slug != "preview-market" ||
		m.form.a != "strategy-a" || m.form.b != "strategy-b" {
		t.Fatal("opening a preview changed the active strategy pair")
	}
	rows := ansi.Strip(strings.Join(m.browseRows(100, 20), "\n"))
	for _, want := range []string{"真实盘口模拟", "运行策略 A/B", "strategy-a", "strategy-b", "退出后重新设置"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("active strategy lacks %q: %s", want, rows)
		}
	}
	if row := m.bookVerification(papermcp.Leg{}, 100); !strings.Contains(row, "只读") || !strings.Contains(row, "不参与交易") {
		t.Fatalf("preview looks tradeable: %s", row)
	}
}

func TestDashboardDistinguishesObservationFromPaper(t *testing.T) {
	m := model{width: 120, form: newSetup(), session: &session{}}
	for _, test := range []struct {
		mode runMode
		want string
	}{{liveObserve, "只观察"}, {livePaper, "真实模拟"}, {liveScan, "扫描模拟"}, {demo, "演示"}} {
		m.form.mode = test.mode
		if line := ansi.Strip(m.dashboardHeader()); !strings.Contains(line, "["+test.want+"]") {
			t.Fatalf("active mode missing: %s", line)
		}
	}
}

func TestAutoScanShowsCountersAndOnlyTheSelectedMarket(t *testing.T) {
	m := model{width: 120, height: 24, languageChosen: true, session: &session{}, form: newSetup()}
	m.form.mode, m.form.a, m.form.b = liveScan, "old-market-a", "old-market-b"
	m.value = taker.View{ScanMarkets: 24, ScanEligible: 16, ScanProfitable: 1}
	rows := ansi.Strip(strings.Join(m.browseRows(100, 20), "\n"))
	if !strings.Contains(rows, "已扫描 24 · 可报价 16 · 可执行 1") || strings.Contains(rows, "old-market") || strings.Contains(rows, "退出后重新设置") {
		t.Fatalf("misleading scan panel: %s", rows)
	}
	if narrow := strings.Join(m.browseRows(23, 20), "\n"); !strings.Contains(narrow, "可报价 16\n可执行 1") {
		t.Fatalf("narrow scan panel hides actionable count: %s", narrow)
	}
	m.value.Snapshot.Legs = []papermcp.Leg{{Slug: "selected-market", Outcome: "Yes"}, {Slug: "selected-market", Outcome: "No"}}
	rows = ansi.Strip(strings.Join(m.browseRows(100, 20), "\n"))
	if !strings.Contains(rows, "A 是  selected-market") || !strings.Contains(rows, "B 否  selected-market") {
		t.Fatalf("selected market is missing: %s", rows)
	}
	entry := "20:00:00 [MERGED] shares=5 realized=0.05"
	if actions := recentActions([]string{entry}); len(actions) != 1 || !strings.Contains(chinese.diagnostic(actions[0]), "[模拟合并]") {
		t.Fatalf("missing merge event: %v", actions)
	}
}

func TestBookVerificationDoesNotTreatQuietMarketAsStale(t *testing.T) {
	verified, lastChange := int64(50), int64(900000)
	m := model{form: newSetup()}
	leg := papermcp.Leg{BookReady: true, VerifiedAgeMS: &verified, ReceiveAgeMS: &lastChange}
	row := ansi.Strip(m.bookVerification(leg, 100))
	if !strings.Contains(row, "50ms") || strings.Contains(row, "900000") || strings.Contains(row, "过期") {
		t.Fatalf("verification age confused with last book change: %s", row)
	}
	leg.BookReady = false
	if row := ansi.Strip(m.bookVerification(leg, 100)); !strings.Contains(row, "未核验") {
		t.Fatalf("unverified book presented as current: %s", row)
	}
	leg.BookReady = true
	verified = 2001
	if row := ansi.Strip(m.bookVerification(leg, 100)); !strings.Contains(row, "核验已过期") {
		t.Fatalf("expired verification presented as current: %s", row)
	}
}

func TestExecutionReasonRemainsVisibleWithQuote(t *testing.T) {
	m := model{form: newSetup(), value: taker.View{
		Quote:  &taker.Quote{NetFloor: decimal.New(1, -2)},
		Reason: "cooldown after hedge", Phase: "COOLDOWN", CooldownUntil: time.Now().Add(30 * time.Second),
	}}
	rows := ansi.Strip(strings.Join(m.executionSummaryRows(120), "\n"))
	for _, want := range []string{"单腿平仓后冷却", "秒后重试", "报价含费", "预计最低净收益"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("execution explanation lacks %q: %s", want, rows)
		}
	}
	m.value.Reason = taker.ErrStale.Error()
	rows = ansi.Strip(strings.Join(m.executionSummaryRows(120), "\n"))
	if !strings.Contains(rows, "盘口核验已过期") {
		t.Fatalf("quote hid stale verification warning: %s", rows)
	}
}

func TestPairedPositionIsShownAsUnsettled(t *testing.T) {
	m := model{form: newSetup(), width: 120, session: &session{}}
	m.value.Phase = "IDLE"
	m.value.Reason = "paired position awaiting settlement"
	m.value.Ledger.Paired.Shares = decimal.NewFromInt(5)
	rows := ansi.Strip(strings.Join(m.accountRows(), "\n"))
	if !strings.Contains(rows, "待结算 / 单腿  5 / 0") || !strings.Contains(rows, "已实现  $0.00000") {
		t.Fatalf("position was confused with realized profit: %s", rows)
	}
	if header := ansi.Strip(m.dashboardHeader()); !strings.Contains(header, "持仓待结算") {
		t.Fatalf("holding a position still looks idle: %s", header)
	}
	if reason := strings.Join(m.executionSummaryRows(120), "\n"); !strings.Contains(reason, "双腿已买齐，等待结算") {
		t.Fatalf("unsettled position reason untranslated: %s", reason)
	}
}

func TestStrategyShortcutLeavesReadOnlyCatalog(t *testing.T) {
	m := model{ctx: context.Background(), form: newSetup(), session: &session{}}
	m.openCatalog()
	m.catalog.pane = 2
	m.preview = &bookPreview{market: catalogMarket{Slug: "preview"}}
	m.Update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	if m.catalogActive || m.preview != nil || m.bookLeg != 1 {
		t.Fatal("B shortcut did not return from search results to active strategy book")
	}
	m.openCatalog()
	m.catalog.pane = 0
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if !m.catalogActive || m.catalog.query != "a" {
		t.Fatal("strategy shortcut swallowed market search input")
	}
}

func TestCancelledFOKRemainsVisibleInChinese(t *testing.T) {
	for _, entry := range []string{
		"12:00:00.001 [A UNFILLED] FOK cancelled; waiting for new quote",
		"12:00:00.002 [B UNFILLED] FOK cancelled; waiting for hedge deadline",
	} {
		actions := recentActions([]string{entry})
		if len(actions) != 1 || !strings.Contains(chinese.diagnostic(actions[0]), "无法全量成交") {
			t.Fatal("FOK cancellation disappeared from execution log or remained untranslated")
		}
	}
	m := model{form: newSetup(), value: taker.View{Reason: "a FOK unfilled; waiting for new quote"}}
	if rows := strings.Join(m.executionSummaryRows(100), "\n"); !strings.Contains(rows, "A 腿无法全量成交，等待新报价") {
		t.Fatalf("A FOK cancellation lacks explanation: %s", rows)
	}
	m.value.Reason = "confirming B cancellation before hedge"
	if rows := strings.Join(m.executionSummaryRows(100), "\n"); !strings.Contains(rows, "正在确认 B 腿已取消") {
		t.Fatalf("B cancellation confirmation lacks explanation: %s", rows)
	}
}

func TestUnknownExecutionCannotDisappearFromRiskDisplay(t *testing.T) {
	m := model{form: newSetup(), width: 120, session: &session{}, value: taker.View{
		Phase: "EXECUTION UNKNOWN", Paused: true,
		Reason: "execution outcome unknown; reconciliation required",
	}}
	if header := ansi.Strip(m.dashboardHeader()); !strings.Contains(header, "成交结果待核对") {
		t.Fatalf("unknown execution reduced to generic pause: %s", header)
	}
	logs := recentActions([]string{"12:00:00.001 [EXECUTION_UNKNOWN] confirmed_unpaired=5 reason=execution outcome unknown; reconciliation required"})
	if len(logs) != 1 {
		t.Fatal("unknown execution warning was discarded")
	}
	if text := chinese.diagnostic(logs[0]); !strings.Contains(text, "已确认未配对=5") || strings.Contains(text, "confirmed_") {
		t.Fatalf("unknown execution quantity remains untranslated: %s", text)
	}
	if rows := strings.Join(m.executionSummaryRows(120), "\n"); !strings.Contains(rows, "需核对成交记录") {
		t.Fatalf("missing actionable unknown execution explanation: %s", rows)
	}
}
