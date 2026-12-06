package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"Polymarket/internal/polymarket"

	tea "charm.land/bubbletea/v2"
	"github.com/shopspring/decimal"
)

type modalKind int

const (
	modalNone modalKind = iota
	modalSearch
	modalSettings
)

type searchModal struct {
	query       string
	loading     bool
	err         string
	events      []polymarket.SearchEvent
	eventIdx    int
	marketIdx   int
	pane        int // 0=input, 1=events, 2=markets
	previewBook *polymarket.RESTBook
	previewYes  bool
	pinSlotA    *polymarket.Market
}

type searchDoneMsg struct {
	events []polymarket.SearchEvent
	err    error
}

type settingsModal struct {
	maxTrade     string
	minEdgeBps   string
	fixedShares  string
	maxDailyLoss string
	observeOnly  bool
	enNRYes      bool
	enNRNo       bool
	enNRConv     bool
	enThresh     bool
	enMaker      bool
	enExtData    bool
	focus        int
	err          string
}

func (m *Model) openSearchModal() {
	m.activeModal = modalSearch
	m.search.pane = 0
	m.search.err = ""
}

func (m *Model) openSettingsModal() {
	c := m.engineCfg
	m.settings = settingsModal{
		maxTrade:     c.Risk.MaxTradeUSD.String(),
		minEdgeBps:   c.Risk.MinEdgeBps.String(),
		fixedShares:  c.Risk.FixedShares.String(),
		maxDailyLoss: c.Risk.MaxDailyLoss.String(),
		observeOnly:  m.snap.ObserveOnly,
		enNRYes:      c.Strategy.EnableNegRiskYes,
		enNRNo:       c.Strategy.EnableNegRiskNo,
		enNRConv:     c.Strategy.EnableNegRiskConvert,
		enThresh:     c.Strategy.EnableThreshold,
		enMaker:      c.Strategy.EnableMakerTaker,
		enExtData:    c.Strategy.EnableExternalData,
	}
	m.activeModal = modalSettings
}

func (m *Model) runSearchCmd(query string) tea.Cmd {
	gamma := m.gamma
	ctx := m.ctx
	return func() tea.Msg {
		sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		evs, err := gamma.SearchEvents(sctx, query)
		return searchDoneMsg{events: evs, err: err}
	}
}

func (m *Model) handleSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	s := &m.search
	k := msg.String()
	switch k {
	case "esc":
		m.activeModal = modalNone
		return nil
	case "tab":
		if len(s.events) > 0 {
			s.pane = (s.pane + 1) % 3
		}
		return nil
	case "shift+tab":
		if len(s.events) > 0 {
			s.pane = (s.pane + 2) % 3
		}
		return nil
	case "enter":
		switch s.pane {
		case 0:
			q := strings.TrimSpace(s.query)
			if q == "" {
				return nil
			}
			s.loading = true
			s.err = ""
			s.events = nil
			s.eventIdx, s.marketIdx = 0, 0
			return m.runSearchCmd(q)
		case 1:
			if len(s.events) > 0 {
				s.pane = 2
				s.marketIdx = 0
			}
			return nil
		case 2:
			mkt, ok := s.selectedMarket()
			if !ok {
				return nil
			}
			// In Launchpad: fill Manual A or B field!
			if m.engine == nil {
				if m.lp.currentField() == lfManualB {
					m.lp.manualSlugB = mkt.Slug
				} else {
					m.lp.manualSlugA = mkt.Slug
				}
				m.activeModal = modalNone
				return nil
			}
			// In live Dashboard: press Enter twice to pin A then B into live manual pair!
			if s.pinSlotA == nil {
				cp := mkt
				s.pinSlotA = &cp
				return nil
			}
			if s.pinSlotA.Slug != mkt.Slug {
				m.engine.PinManualPair(m.ctx, *s.pinSlotA, "No", mkt, "No", decimal.NewFromInt(1))
				s.pinSlotA = nil
				m.activeModal = modalNone
			}
			return nil
		}
	case "up":
		if s.pane == 1 && s.eventIdx > 0 {
			s.eventIdx--
			s.marketIdx = 0
		} else if s.pane == 2 && s.marketIdx > 0 {
			s.marketIdx--
		}
		return nil
	case "down":
		if s.pane == 0 && len(s.events) > 0 {
			s.pane = 1
		} else if s.pane == 1 && s.eventIdx < len(s.events)-1 {
			s.eventIdx++
			s.marketIdx = 0
		} else if s.pane == 2 && len(s.events) > 0 && s.marketIdx < len(s.events[s.eventIdx].Markets)-1 {
			s.marketIdx++
		}
		return nil
	case "ctrl+u":
		if s.pane == 0 {
			s.query = ""
		}
		return nil
	case "backspace":
		if s.pane == 0 && len(s.query) > 0 {
			r := []rune(s.query)
			s.query = string(r[:len(r)-1])
		}
		return nil
	default:
		if s.pane == 0 && msg.Key().Text != "" {
			s.query += msg.Key().Text
		}
	}
	return nil
}

func (s *searchModal) selectedMarket() (polymarket.Market, bool) {
	if s.eventIdx < 0 || s.eventIdx >= len(s.events) {
		return polymarket.Market{}, false
	}
	mkts := s.events[s.eventIdx].Markets
	if s.marketIdx < 0 || s.marketIdx >= len(mkts) {
		return polymarket.Market{}, false
	}
	return mkts[s.marketIdx], true
}

func (m *Model) renderSearchModal() string {
	l := m.lp.lang
	s := &m.search
	boxW := min(100, max(60, m.width-4))
	boxH := min(24, max(14, m.height-4))

	var rows []string
	prompt := styleAccent.Render("> ") + s.query
	if s.query == "" {
		prompt = styleAccent.Render("> ") + styleDim.Render(l.T("输入关键词、slug 或 Polymarket 事件链接后按 Enter 搜索", "Type keyword, slug, or Polymarket event URL + Enter"))
	}
	rows = append(rows, prompt)
	rows = append(rows, styleDim.Render(strings.Repeat("─", boxW-4)))

	if s.pinSlotA != nil {
		rows = append(rows, styleYellow.Render(fmt.Sprintf(l.T("已选 A 腿: %s — 请再选一个市场按 Enter 加入监控配对", "Pinned Leg A: %s — select Leg B + Enter to pin pair"), s.pinSlotA.Slug)))
	}

	switch {
	case s.loading:
		rows = append(rows, styleYellow.Render(l.T("正在通过纯 Go 请求 Gamma API...", "Querying Polymarket Gamma API...")))
	case s.err != "":
		rows = append(rows, styleRed.Render(l.T("搜索失败: ", "Error: ")+s.err))
	case len(s.events) == 0:
		rows = append(rows, styleDim.Render(l.T("暂无结果", "No results yet")))
	default:
		listH := max(4, boxH-7)
		halfW := (boxW - 5) / 2
		evRows := make([]string, 0, listH)
		for i := 0; i < min(len(s.events), listH); i++ {
			ev := s.events[i]
			tag := ""
			if ev.NegRisk {
				tag = "[NR] "
			}
			line := fmt.Sprintf("%d. %s%s", i+1, tag, ev.Title)
			if i == s.eventIdx {
				evRows = append(evRows, styleAccent.Render("> "+trunc(line, halfW-2)))
			} else {
				evRows = append(evRows, "  "+trunc(line, halfW-2))
			}
		}
		mkts := s.events[s.eventIdx].Markets
		mRows := make([]string, 0, listH)
		for i := 0; i < min(len(mkts), listH); i++ {
			mk := mkts[i]
			fee := mk.FeeRate.Mul(decimal.NewFromInt(100)).StringFixed(0) + "%"
			line := fmt.Sprintf("%s (Y:%s N:%s F:%s)", mk.DisplayLabel(), mk.YesRefPrice.StringFixed(2), mk.NoRefPrice.StringFixed(2), fee)
			if i == s.marketIdx {
				mRows = append(mRows, styleGreen.Render("> "+trunc(line, halfW-2)))
			} else {
				mRows = append(mRows, "  "+trunc(line, halfW-2))
			}
		}
		for len(evRows) < listH {
			evRows = append(evRows, "")
		}
		for len(mRows) < listH {
			mRows = append(mRows, "")
		}
		for i := 0; i < listH; i++ {
			rows = append(rows, fillStyled(evRows[i], halfW)+styleBorder.Render("│")+fillStyled(mRows[i], halfW))
		}
	}

	rows = append(rows, styleDim.Render(l.T("[Tab] 切换栏位  [↑/↓] 选择  [Enter] 搜索/确认  [Esc] 关闭",
		"[Tab] Switch Pane  [↑/↓] Move  [Enter] Search/Select  [Esc] Close")))
	return strings.Join(drawBox(l.T("纯 Go 市场搜索", "PURE-GO MARKET SEARCH"), rows, boxW, boxH, true), "\n")
}

func (m *Model) handleSettingsKey(msg tea.KeyPressMsg) {
	st := &m.settings
	k := msg.String()
	const numFields = 6
	switch k {
	case "esc":
		m.activeModal = modalNone
		return
	case "tab", "down":
		st.focus = (st.focus + 1) % numFields
		return
	case "shift+tab", "up":
		st.focus = (st.focus - 1 + numFields) % numFields
		return
	case "enter":
		maxT, err1 := decimal.NewFromString(strings.TrimSpace(st.maxTrade))
		minE, err2 := decimal.NewFromString(strings.TrimSpace(st.minEdgeBps))
		fixQ, err3 := decimal.NewFromString(strings.TrimSpace(st.fixedShares))
		maxL, err4 := decimal.NewFromString(strings.TrimSpace(st.maxDailyLoss))
		if err1 != nil || !maxT.IsPositive() || err2 != nil || minE.IsNegative() || err3 != nil || fixQ.IsNegative() || err4 != nil || !maxL.IsPositive() {
			st.err = m.lp.lang.T("数值格式无效，请检查", "Invalid numeric input")
			return
		}
		m.engineCfg.Risk.MaxTradeUSD = maxT
		m.engineCfg.Risk.MinEdgeBps = minE
		m.engineCfg.Risk.FixedShares = fixQ
		m.engineCfg.Risk.MaxDailyLoss = maxL
		m.engineCfg.Strategy.MaxTradeUSD = maxT
		m.engineCfg.Strategy.MinEdgeBps = minE
		m.engineCfg.Strategy.FixedShares = fixQ
		m.engineCfg.Strategy.EnableNegRiskYes = st.enNRYes
		m.engineCfg.Strategy.EnableNegRiskNo = st.enNRNo
		m.engineCfg.Strategy.EnableNegRiskConvert = st.enNRConv
		m.engineCfg.Strategy.EnableThreshold = st.enThresh
		m.engineCfg.Strategy.EnableMakerTaker = st.enMaker
		m.engineCfg.Strategy.EnableExternalData = st.enExtData
		if m.engine != nil {
			m.engine.HotUpdateParams(m.engineCfg.Strategy, m.engineCfg.Risk, st.observeOnly)
		}
		m.activeModal = modalNone
		return
	}

	switch st.focus {
	case 4:
		if k == "left" || k == "right" || k == "space" {
			st.observeOnly = !st.observeOnly
		}
	case 5:
		switch k {
		case "1":
			st.enNRYes = !st.enNRYes
		case "2":
			st.enNRNo = !st.enNRNo
		case "3":
			st.enNRConv = !st.enNRConv
		case "4":
			st.enThresh = !st.enThresh
		case "5":
			st.enMaker = !st.enMaker
		case "6":
			st.enExtData = !st.enExtData
		}
	default:
		var target *string
		switch st.focus {
		case 0:
			target = &st.maxTrade
		case 1:
			target = &st.minEdgeBps
		case 2:
			target = &st.fixedShares
		case 3:
			target = &st.maxDailyLoss
		}
		if k == "backspace" && len(*target) > 0 {
			*target = (*target)[:len(*target)-1]
		} else if k == "ctrl+u" {
			*target = ""
		} else if txt := msg.Key().Text; txt != "" && strings.ContainsAny(txt, "0123456789.") {
			*target += txt
		}
	}
}

func (m *Model) renderSettingsModal() string {
	l := m.lp.lang
	st := &m.settings
	boxW := min(76, max(52, m.width-6))
	chk := func(on bool, s string) string {
		if on {
			return styleGreen.Render("[x]" + s)
		}
		return styleDim.Render("[ ]" + s)
	}
	items := []struct{ label, val string }{
		{l.T("单笔上限 ($)", "Max Trade ($)"), "$" + st.maxTrade},
		{l.T("最低净边际 (bps)", "Min Edge (bps)"), st.minEdgeBps},
		{l.T("固定份额 (0=动态)", "Fixed Shares (0=Dyn)"), st.fixedShares},
		{l.T("日亏熔断 ($)", "Daily Loss Stop ($)"), "-$" + st.maxDailyLoss},
		{l.T("只读观察模式 [←/→]", "Observe Only [←/→]"), fmt.Sprintf("< %t >", st.observeOnly)},
		{l.T("策略开关 [1-6]", "Strategies [1-6]"), strings.Join([]string{
			chk(st.enNRYes, "1:NR-Y"), chk(st.enNRNo, "2:NR-N"), chk(st.enNRConv, "3:CONV"),
			chk(st.enThresh, "4:MONO"), chk(st.enMaker, "5:MK0%"), chk(st.enExtData, "6:DATA"),
		}, " ")},
	}
	rows := []string{styleDim.Render(l.T("热更新立即生效，不清空当前账本与持仓。", "Hot-applied live without resetting ledger or positions."))}
	for i, it := range items {
		line := padRight(it.label, 24) + " " + it.val
		if i == st.focus {
			rows = append(rows, styleAccent.Render("> ")+styleTitle.Render(line))
		} else {
			rows = append(rows, "  "+styleText.Render(line))
		}
	}
	if st.err != "" {
		rows = append(rows, styleRed.Render("! "+st.err))
	}
	rows = append(rows, styleGreen.Render(l.T("[Enter] 立即生效  [Esc] 取消", "[Enter] Apply Live  [Esc] Cancel")))
	return strings.Join(drawBox(l.T("热调风控与策略参数", "HOT SETTINGS"), rows, boxW, len(rows)+2, true), "\n")
}
