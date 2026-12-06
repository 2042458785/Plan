package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"
)

func (m *Model) renderDashboard() string {
	l := m.lp.lang
	header := m.renderHeader()
	footer := m.renderFooter()

	availH := m.height - 2
	if m.width < 80 || availH < 14 {
		msg := styleYellow.Render(l.T("请放大终端窗口（建议 >= 100x26）以完整显示套利工作台。",
			"Enlarge terminal (recommended >= 100x26) for full quant dashboard."))
		lines := []string{header, msg}
		for len(lines) < m.height-1 {
			lines = append(lines, "")
		}
		return strings.Join(append(lines, footer), "\n")
	}

	bottomH := max(8, availH*34/100)
	topH := availH - bottomH
	leftW := m.width * 56 / 100
	rightW := m.width - leftW - 1

	scanPane := drawBox(
		l.T("实时套利机会扫描榜 [↑↓选择]", "LIVE ARBITRAGE SCANNER [↑↓ Select]"),
		m.renderScannerRows(leftW-2, topH-2),
		leftW, topH, m.activeModal == modalNone && m.focusPane == 0,
	)
	bookPane := drawBox(
		l.T("多腿深度对照与定价拆解 [←→切腿]", "MULTI-LEG BOOK & PRICING [←→ Leg]"),
		m.renderBookRows(rightW-2, topH-2),
		rightW, topH, m.activeModal == modalNone && m.focusPane == 1,
	)

	var execTitle string
	var execRows []string
	switch m.bottomTab {
	case 1:
		execTitle = l.T("成交明细剖析 [T切快讯/AI]", "TRADE FORENSICS [T: News/AI]")
		execRows = m.renderTradeRows(leftW-2, bottomH-2)
	case 2:
		execTitle = l.T("快讯防撞盾 / AI规则审计 / 外部定价 [T切日志]", "NEWS SHIELD / AI AUDIT / FEEDS [T: Logs]")
		execRows = m.renderIntelRows(leftW-2, bottomH-2)
	default:
		execTitle = l.T("关键执行与风控日志 [T切成交表]", "EXECUTION & RISK LOG [T: Trades]")
		execRows = m.renderLogRows(leftW-2, bottomH-2)
	}
	execPane := drawBox(execTitle, execRows, leftW, bottomH, m.activeModal == modalNone && m.focusPane == 2)
	acctPane := drawBox(
		l.T("账户 / 持仓 / 风控护栏", "PORTFOLIO & RISK GUARDRAILS"),
		m.renderPortfolioRows(rightW-2),
		rightW, bottomH, false,
	)

	lines := make([]string, 0, m.height)
	lines = append(lines, header)
	lines = append(lines, joinHorizontal(scanPane, bookPane)...)
	lines = append(lines, joinHorizontal(execPane, acctPane)...)
	lines = append(lines, footer)
	return strings.Join(lines, "\n")
}

func (m *Model) renderHeader() string {
	l := m.lp.lang
	s := m.snap

	phaseTxt := l.PhaseLabel(s.Phase)
	switch s.Phase {
	case "SCANNING", "EXECUTING":
		phaseTxt = styleGreen.Render(phaseTxt)
	case "PAUSED", "COOLDOWN", "OBSERVE":
		phaseTxt = styleYellow.Render(phaseTxt)
	case "CIRCUIT_STOP", "FEED_ERROR":
		phaseTxt = styleRed.Render(phaseTxt)
	default:
		phaseTxt = styleAccent.Render(phaseTxt)
	}

	wsTxt := styleRed.Render("WS:DOWN")
	if s.WS.Connected {
		if s.WS.RTTMS >= 0 {
			wsTxt = styleGreen.Render(fmt.Sprintf("WS:%dms", s.WS.RTTMS))
		} else {
			wsTxt = styleGreen.Render("WS:OK")
		}
	}

	booksTxt := fmt.Sprintf("%s:%d/%d", l.T("盘口", "Books"), s.Scan.BooksReady, s.Scan.BooksTotal)
	cashTxt := l.T("可用:$", "Cash:$") + fmtMoney(s.Portfolio.Cash)
	lockedTxt := l.T("锁定:", "Lock:") + fmtSignedMoney(s.Portfolio.LockedArbPnL, 4)
	realTxt := l.T("已实现:", "Real:") + fmtSignedMoney(s.Portfolio.RealizedPnL, 4)

	parts := []string{
		styleTitle.Render("[" + l.ModeName(s.Mode) + "]"),
		phaseTxt,
		wsTxt,
		booksTxt,
		cashTxt,
		lockedTxt,
		realTxt,
	}
	line := parts[0]
	for _, p := range parts[1:] {
		cand := line + styleDim.Render(" | ") + p
		if ansi.StringWidth(cand) <= m.width {
			line = cand
		}
	}
	return fillStyled(line, m.width)
}

func (m *Model) renderFooter() string {
	l := m.lp.lang
	keys := l.T(
		"[↑↓]选机会  [←→]切腿  [T]日志/成交  [Ctrl+F]搜盘口  [S]热调参数  [P]暂停  [R]重连  [L]中/EN  [Q]退出",
		"[↑↓]Select  [←→]Leg  [T]Logs/Trades  [Ctrl+F]Search  [S]Settings  [P]Pause  [R]Reconnect  [L]ZH/EN  [Q]Quit",
	)
	return styleDim.Render(trunc(keys, m.width))
}

func (m *Model) renderScannerRows(width, height int) []string {
	l := m.lp.lang
	sc := m.snap.Scan
	var rows []string

	// Row 1: compact telemetry banner
	stats := fmt.Sprintf(
		l.T("事件:%d (NR:%d 阈值:%d MK0%%:%d 外部:%d) | 报价:%d | 毛正:%s | 可执行:%s",
			"Ev:%d (NR:%d Mono:%d MK0%%:%d Data:%d) | Q:%d | Raw+:%s | Exec:%s"),
		sc.EventsTotal, sc.NegRiskClean, sc.ThresholdPairs, sc.MakerCandidates, sc.DataSignals,
		sc.Evaluated,
		styleYellow.Render(fmt.Sprintf("%d", sc.RawPositive)),
		styleGreen.Render(fmt.Sprintf("%d", sc.Executable)),
	)
	rows = append(rows, trunc(stats, width))

	// Row 2: fixed aligned table header
	// Columns: [marker 2] KIND(7) | EVENT(flex) | L(2) | COST(7) | EDGE(7) | Q(5) | STATUS(9)
	const (
		wKind   = 7
		wLegs   = 2
		wCost   = 7
		wEdge   = 8
		wShares = 5
		wStatus = 9
	)
	wTitle := max(10, width-2-wKind-wLegs-wCost-wEdge-wShares-wStatus-6)
	hdr := "  " +
		padRight(l.T("策略", "KIND"), wKind) + " " +
		padRight(l.T("市场 / 事件", "EVENT / PAIR"), wTitle) + " " +
		padLeft("L", wLegs) + " " +
		padLeft(l.T("成本", "COST"), wCost) + " " +
		padLeft(l.T("净bps", "EDGE"), wEdge) + " " +
		padLeft(l.T("份额", "QTY"), wShares) + " " +
		padRight(l.T("状态", "STATUS"), wStatus)
	rows = append(rows, styleTitle.Render(hdr))

	opps := sc.Opportunities
	if len(opps) == 0 {
		rows = append(rows, styleDim.Render(l.T("  正在拉取 Polymarket 事件与实时订单簿...", "  Loading Polymarket events & live order books...")))
		return rows
	}

	maxRows := max(1, height-2)
	if m.selectedOpp >= len(opps) {
		m.selectedOpp = len(opps) - 1
	}
	if m.selectedOpp < 0 {
		m.selectedOpp = 0
	}
	start := 0
	if m.selectedOpp >= maxRows {
		start = m.selectedOpp - maxRows + 1
	}
	end := min(len(opps), start+maxRows)

	for i := start; i < end; i++ {
		o := opps[i]
		marker := "  "
		if i == m.selectedOpp {
			marker = styleAccent.Render("> ")
		}

		kindStr := padRight(string(o.Kind), wKind)
		if o.Executable {
			kindStr = styleGreen.Render(kindStr)
		} else if o.RejectReason == "FEE_ERASED_EDGE" {
			kindStr = styleYellow.Render(kindStr)
		} else {
			kindStr = styleText.Render(kindStr)
		}

		name := o.EventTitle
		if name == "" {
			name = o.Summary
		}
		nameStr := padRight(name, wTitle)
		if i == m.selectedOpp {
			nameStr = styleTitle.Render(nameStr)
		}

		costTxt := "--"
		edgeTxt := padLeft("--", wEdge)
		qtyTxt := "--"
		if o.RejectReason != "WAITING_BOOK" && o.RejectReason != "EMPTY_SIDE" {
			unitCost := o.TotalCost
			if o.Shares.IsPositive() {
				unitCost = o.TotalCost.DivRound(o.Shares, 4)
			}
			costTxt = unitCost.StringFixed(3)
			edgeTxt = fmtSignedBps(o.NetEdgeBps, wEdge)
			qtyTxt = o.Shares.StringFixed(0)
		}

		stLabel := padRight(l.RejectLabel(o.RejectReason), wStatus)
		switch o.RejectReason {
		case "":
			stLabel = styleGreen.Render(stLabel)
		case "FEE_ERASED_EDGE":
			stLabel = styleYellow.Render(stLabel)
		case "WAITING_BOOK", "EMPTY_SIDE":
			stLabel = styleDim.Render(stLabel)
		default:
			stLabel = styleDim.Render(stLabel)
		}

		line := marker + kindStr + " " + nameStr + " " +
			padLeft(fmt.Sprintf("%d", len(o.Legs)), wLegs) + " " +
			padLeft(costTxt, wCost) + " " +
			edgeTxt + " " +
			padLeft(qtyTxt, wShares) + " " +
			stLabel
		rows = append(rows, line)
	}
	return rows
}

func (m *Model) renderBookRows(width, height int) []string {
	l := m.lp.lang
	opps := m.snap.Scan.Opportunities
	if len(opps) == 0 || m.selectedOpp < 0 || m.selectedOpp >= len(opps) {
		return []string{styleDim.Render(l.T("等待盘口数据...", "Waiting for order books..."))}
	}
	opp := opps[m.selectedOpp]
	var rows []string

	// Header summary for selected opportunity
	rows = append(rows, styleAccent.Render(fmt.Sprintf("[%s] %s", opp.Kind, trunc(opp.Summary, width-10))))
	feePct := opp.FeeRateMax.Mul(decimal.NewFromInt(100)).StringFixed(0) + "%"
	mathLine := fmt.Sprintf(
		l.T("成本:$%s  费:$%s(档%s)  兑付:$%s  毛:%sbps  净:%sbps",
			"Cost:$%s Fee:$%s(%s) Pay:$%s Gr:%s Net:%s"),
		opp.TotalCost.StringFixed(4),
		opp.TotalFees.StringFixed(4),
		feePct,
		opp.PayoutPerUnit.Mul(maxDec(opp.Shares, decimal.NewFromInt(1))).StringFixed(2),
		opp.GrossEdgeBps.StringFixed(0),
		opp.NetEdgeBps.StringFixed(1),
	)
	rows = append(rows, trunc(mathLine, width))

	// Compact synchronized leg summary table (all legs visible at once!)
	rows = append(rows, styleTitle.Render(
		"  "+padRight(l.T("腿/方向", "LEG"), max(12, width-34))+" "+
			padLeft("BID", 6)+" "+padLeft("ASK", 6)+" "+padLeft("VWAP", 6)+" "+padLeft("DEPTH", 7),
	))

	if m.selectedLeg >= len(opp.Legs) {
		m.selectedLeg = 0
	}
	maxLegSummary := min(len(opp.Legs), max(2, height/2-2))
	for i := 0; i < maxLegSummary; i++ {
		lg := opp.Legs[i]
		mark := "  "
		if i == m.selectedLeg {
			mark = styleAccent.Render("> ")
		}
		sideTag := styleGreen.Render("B")
		if lg.Side == "sell" {
			sideTag = styleRed.Render("S")
		}
		if lg.IsMaker {
			sideTag = styleAccent.Render("M0%")
		}
		label := fmt.Sprintf("%s %s %s", sideTag, lg.Outcome, lg.Market.DisplayLabel())
		bidStr, askStr, vwapStr, depStr := "--", "--", "--", "--"
		if len(lg.Book.Bids) > 0 {
			bidStr = styleGreen.Render(padLeft(lg.Book.Bids[0].Price.StringFixed(3), 6))
		}
		if len(lg.Book.Asks) > 0 {
			askStr = styleRed.Render(padLeft(lg.Book.Asks[0].Price.StringFixed(3), 6))
			depStr = padLeft(lg.Book.Asks[0].Size.StringFixed(0), 7)
		}
		if lg.Side == "sell" && len(lg.Book.Bids) > 0 {
			depStr = padLeft(lg.Book.Bids[0].Size.StringFixed(0), 7)
		}
		if lg.Sweep.VWAP.IsPositive() {
			vwapStr = styleYellow.Render(padLeft(lg.Sweep.VWAP.StringFixed(3), 6))
		}
		line := mark + padRight(label, max(12, width-34)) + " " +
			padLeft(bidStr, 6) + " " + padLeft(askStr, 6) + " " + padLeft(vwapStr, 6) + " " + depStr
		rows = append(rows, line)
	}

	// Remaining height: full Bid/Ask depth book with ASCII depth bars for focused leg!
	remH := height - len(rows)
	if remH < 3 || len(opp.Legs) == 0 {
		return rows
	}
	focused := opp.Legs[m.selectedLeg]
	ageStr := "--"
	if !focused.Book.UpdatedAt.IsZero() {
		ageStr = fmt.Sprintf("%dms", time.Since(focused.Book.UpdatedAt).Milliseconds())
	}
	rows = append(rows, styleDim.Render(strings.Repeat("─", width)))
	rows = append(rows, styleTitle.Render(trunc(
		fmt.Sprintf(l.T("深度 [%d/%d] %s (%s) · 更新:%s", "DEPTH [%d/%d] %s (%s) · Age:%s"),
			m.selectedLeg+1, len(opp.Legs), focused.Market.DisplayLabel(), focused.Outcome, ageStr),
		width,
	)))

	depthRows := remH - 2
	if depthRows <= 0 {
		return rows
	}
	sideW := (width - 1) / 2
	barW := max(4, sideW-16)
	maxSz := decimal.Zero
	for i := 0; i < depthRows; i++ {
		if i < len(focused.Book.Bids) && focused.Book.Bids[i].Size.GreaterThan(maxSz) {
			maxSz = focused.Book.Bids[i].Size
		}
		if i < len(focused.Book.Asks) && focused.Book.Asks[i].Size.GreaterThan(maxSz) {
			maxSz = focused.Book.Asks[i].Size
		}
	}
	for i := 0; i < depthRows; i++ {
		leftCell := strings.Repeat(" ", sideW)
		if i < len(focused.Book.Bids) {
			lv := focused.Book.Bids[i]
			leftCell = depthBar(lv.Size, maxSz, barW, true) + " " +
				padLeft(lv.Size.StringFixed(0), 6) + " " +
				styleGreen.Render(padLeft(lv.Price.StringFixed(3), 6))
		}
		rightCell := strings.Repeat(" ", sideW)
		if i < len(focused.Book.Asks) {
			lv := focused.Book.Asks[i]
			rightCell = styleRed.Render(padLeft(lv.Price.StringFixed(3), 6)) + " " +
				padLeft(lv.Size.StringFixed(0), 6) + " " +
				depthBar(lv.Size, maxSz, barW, false)
		}
		rows = append(rows, fillStyled(leftCell, sideW)+" "+fillStyled(rightCell, sideW))
	}
	return rows
}

func (m *Model) renderLogRows(width, height int) []string {
	l := m.lp.lang
	logs := m.snap.Logs
	if len(logs) == 0 {
		return []string{styleDim.Render(l.T("等待信号、成交或风控事件...", "Waiting for signal, fill, or risk event..."))}
	}
	start := max(0, len(logs)-height)
	out := make([]string, 0, height)
	for _, entry := range logs[start:] {
		ts := styleDim.Render(entry.At.Format("15:04:05"))
		tag := "[" + entry.Tag + "]"
		st := styleText
		switch entry.Level {
		case "FILL":
			st = styleGreen
		case "WARN":
			st = styleYellow
		case "ERR":
			st = styleRed
		}
		out = append(out, ts+" "+st.Render(trunc(tag+" "+entry.Message, width-9)))
	}
	return out
}

func (m *Model) renderTradeRows(width, height int) []string {
	l := m.lp.lang
	trades := m.snap.Portfolio.Trades
	if len(trades) == 0 {
		return []string{styleDim.Render(l.T("暂无成交记录（可在演示模式立即体验并发成交与风控）", "No executions yet (try Demo mode to verify parallel fills & hedge)"))}
	}
	hdr := styleTitle.Render(
		padRight("ID", 6) + " " +
			padRight(l.T("策略", "KIND"), 7) + " " +
			padRight(l.T("状态", "STATUS"), 8) + " " +
			padLeft(l.T("份额", "QTY"), 5) + " " +
			padLeft(l.T("净盈亏", "PNL"), 10) + " " +
			padRight(l.T("原因 / 标的", "REASON / EVENT"), max(10, width-40)),
	)
	out := []string{hdr}
	for i := 0; i < min(len(trades), height-1); i++ {
		tr := trades[i]
		pnl := tr.RealizedPnL
		if tr.Status == "HOLD_HEDGED" {
			pnl = tr.LockedPnL
		}
		stTxt := padRight(l.TradeStatus(tr.Status), 8)
		switch tr.Status {
		case "MERGED", "HOLD_HEDGED":
			stTxt = styleGreen.Render(stTxt)
		case "UNWOUND_LOSS":
			stTxt = styleYellow.Render(stTxt)
		default:
			stTxt = styleRed.Render(stTxt)
		}
		row := padRight(tr.ID, 6) + " " +
			padRight(string(tr.Kind), 7) + " " +
			stTxt + " " +
			padLeft(tr.Shares.StringFixed(0), 5) + " " +
			padLeft(fmtSignedMoney(pnl, 4), 10) + " " +
			trunc(tr.Reason, max(10, width-40))
		out = append(out, row)
	}
	return out
}

func (m *Model) renderIntelRows(width, height int) []string {
	l := m.lp.lang
	s := m.snap
	var rows []string

	// Row 1: Live Binance/Deribit Crypto Spot + IV Banner + News Shield counter
	var spotParts []string
	for _, sym := range []string{"BTC", "ETH", "SOL"} {
		if q, ok := s.CryptoQuotes[sym]; ok {
			spotParts = append(spotParts, fmt.Sprintf("%s:$%.0f(IV%.0f%%)", sym, q.Spot, q.AnnualIV*100))
		}
	}
	spotLine := l.T("外部定价源: 等待刷新...", "External Feeds: loading...")
	if len(spotParts) > 0 {
		spotLine = strings.Join(spotParts, "  ")
	}
	if s.ActiveShields > 0 {
		spotLine += "  " + styleRed.Render(fmt.Sprintf(l.T("[快讯盾:%d]", "[SHIELD:%d]"), s.ActiveShields))
	}
	rows = append(rows, styleAccent.Render(trunc(spotLine, width)))

	// Show AI / Heuristic Rule Audit findings first
	for _, af := range s.AuditFindings {
		if len(rows) >= height {
			break
		}
		st := styleYellow
		if af.Severity == "HIGH" {
			st = styleRed
		}
		rows = append(rows, st.Render(trunc(fmt.Sprintf("[%s:%s] %s — %s", af.Source, af.Severity, af.EventSlug, af.Summary), width)))
	}

	// Show recent RSS / News headlines
	for _, ni := range s.NewsItems {
		if len(rows) >= height {
			break
		}
		prefix := styleDim.Render("[NEWS] ")
		if len(ni.MatchedSlugs) > 0 {
			prefix = styleYellow.Render("[MATCH] ")
		}
		rows = append(rows, prefix+trunc(ni.Title, width-8))
	}
	if len(rows) == 1 {
		rows = append(rows, styleDim.Render(l.T("暂无规则风险警告或突发快讯（后台每 45 秒自动巡检）", "No rule warnings or breaking headlines yet (polled every 45s)")))
	}
	return rows
}

func (m *Model) renderPortfolioRows(width int) []string {
	l := m.lp.lang
	p := m.snap.Portfolio
	s := m.snap
	rows := []string{
		fmt.Sprintf("%s  $%s   %s  $%s",
			styleDim.Render(l.T("初始", "Init")), fmtMoney(p.InitialCapital),
			styleTitle.Render(l.T("可用", "Cash")), fmtMoney(p.Cash)),
		fmt.Sprintf("%s  %s   %s  %s",
			styleDim.Render(l.T("已实现", "Real")), fmtSignedMoney(p.RealizedPnL, 4),
			styleDim.Render(l.T("锁定", "Lock")), fmtSignedMoney(p.LockedArbPnL, 4)),
		fmt.Sprintf("%s  $%s   %s  %d/%d",
			styleDim.Render(l.T("累计费", "Fees")), p.TotalFees.StringFixed(4),
			styleDim.Render(l.T("持仓组", "Open")), len(p.OpenPositions), m.engineCfg.Risk.MaxOpenPositions),
		fmt.Sprintf("%s  %d (%s:%d / %s:%d)",
			styleDim.Render(l.T("成交", "Fills")), p.ExecutionsTotal,
			l.T("合并", "Mrg"), p.MergedCount,
			l.T("平仓", "Hdg"), p.UnwoundCount),
		fmt.Sprintf("%s  %d   %s  %d",
			styleDim.Render(l.T("正机会", "Opps+")), s.OpportunitiesSeen,
			styleDim.Render(l.T("近失记录", "NearMiss")), s.NearMissSeen),
	}

	if p.CircuitTripped {
		rows = append(rows, styleRed.Render("! "+trunc(p.CircuitReason, width-2)))
	} else if !s.CooldownUntil.IsZero() && time.Now().Before(s.CooldownUntil) {
		sec := int(time.Until(s.CooldownUntil).Seconds()) + 1
		rows = append(rows, styleYellow.Render(fmt.Sprintf(l.T("冷却中：%d 秒后恢复自动执行", "Cooldown: %ds remaining"), sec)))
	} else {
		rows = append(rows, styleDim.Render(trunc(
			fmt.Sprintf(l.T("护栏: 单笔≤$%s | 净边际≥%sbps | 日熔断-$%s | 日志:%s/",
				"Guard: Max$%s | Min%sbps | Stop-$%s | Dir:%s/"),
				m.engineCfg.Risk.MaxTradeUSD.StringFixed(0),
				m.engineCfg.Risk.MinEdgeBps.StringFixed(0),
				m.engineCfg.Risk.MaxDailyLoss.StringFixed(0),
				s.TelemetryDir),
			width,
		)))
	}
	return rows
}

func maxDec(a, b decimal.Decimal) decimal.Decimal {
	if a.GreaterThan(b) {
		return a
	}
	return b
}
