package tui

import (
	"fmt"
	"strings"
	"time"

	"Polymarket/internal/execution"
	"Polymarket/internal/live"
	"Polymarket/internal/storage"
	"Polymarket/internal/strategy"

	tea "charm.land/bubbletea/v2"
	"github.com/shopspring/decimal"
)

var allModes = []execution.RunMode{
	execution.ModeScanPaper,
	execution.ModeScanObserve,
	execution.ModeManualPaper,
	execution.ModeLiveScan,
	execution.ModeDemoArb,
	execution.ModeDemoLegging,
}

type launchField int

const (
	lfLang launchField = iota
	lfMode
	lfCapital
	lfMaxTrade
	lfMinEdge
	lfFixedShares
	lfMaxDailyLoss
	lfStrats
	lfManualA
	lfOutA
	lfManualB
	lfOutB
	lfPayout
)

type launchpad struct {
	lang          Lang
	modeIdx       int
	capital       string
	maxTrade      string
	minEdgeBps    string
	fixedShares   string
	maxDailyLoss  string
	maxPositions  int
	enNRYes       bool
	enNRNo        bool
	enNRConv      bool
	enThresh      bool
	enMaker       bool
	enExtData     bool
	manualSlugA   string
	manualYesA    bool
	manualSlugB   string
	manualYesB    bool
	manualPayout  string
	focus         int
	replaceOnType bool
	errMsg        string
}

func newLaunchpad(cfg storage.UserConfig) launchpad {
	lp := launchpad{
		lang:         Lang(cfg.Language),
		capital:      cfg.Capital,
		maxTrade:     cfg.MaxTradeUSD,
		minEdgeBps:   cfg.MinEdgeBps,
		fixedShares:  cfg.FixedShares,
		maxDailyLoss: cfg.MaxDailyLoss,
		maxPositions: cfg.MaxOpenPositions,
		enNRYes:      cfg.EnableNegRiskYes,
		enNRNo:       cfg.EnableNegRiskNo,
		enNRConv:     cfg.EnableNegRiskConvert,
		enThresh:     cfg.EnableThreshold,
		enMaker:      cfg.EnableMakerTaker,
		enExtData:    cfg.EnableExternalData,
		manualSlugA:  cfg.ManualSlugA,
		manualYesA:   strings.EqualFold(cfg.ManualOutcomeA, "Yes"),
		manualSlugB:  cfg.ManualSlugB,
		manualYesB:   strings.EqualFold(cfg.ManualOutcomeB, "Yes"),
		manualPayout: cfg.ManualPayout,
		focus:        1, // focus on Mode right away so Enter launches immediately!
		replaceOnType: true,
	}
	if lp.lang != LangZH && lp.lang != LangEN {
		lp.lang = LangZH
	}
	for i, m := range allModes {
		if string(m) == cfg.Mode {
			lp.modeIdx = i
			break
		}
	}
	if lp.maxPositions <= 0 {
		lp.maxPositions = 5
	}
	if lp.manualPayout == "" {
		lp.manualPayout = "1"
	}
	return lp
}

func (lp *launchpad) mode() execution.RunMode {
	return allModes[lp.modeIdx]
}

func (lp *launchpad) fields() []launchField {
	base := []launchField{lfLang, lfMode, lfCapital, lfMaxTrade, lfMinEdge, lfFixedShares, lfMaxDailyLoss}
	if lp.mode() == execution.ModeManualPaper {
		return append(base, lfManualA, lfOutA, lfManualB, lfOutB, lfPayout)
	}
	return append(base, lfStrats)
}

func (lp *launchpad) currentField() launchField {
	fs := lp.fields()
	if lp.focus >= len(fs) {
		lp.focus = len(fs) - 1
	}
	if lp.focus < 0 {
		lp.focus = 0
	}
	return fs[lp.focus]
}

func (lp *launchpad) textTarget() *string {
	switch lp.currentField() {
	case lfCapital:
		return &lp.capital
	case lfMaxTrade:
		return &lp.maxTrade
	case lfMinEdge:
		return &lp.minEdgeBps
	case lfFixedShares:
		return &lp.fixedShares
	case lfMaxDailyLoss:
		return &lp.maxDailyLoss
	case lfManualA:
		return &lp.manualSlugA
	case lfManualB:
		return &lp.manualSlugB
	case lfPayout:
		return &lp.manualPayout
	default:
		return nil
	}
}

func (lp *launchpad) handleKey(msg tea.KeyPressMsg) {
	k := msg.String()
	fs := lp.fields()
	switch k {
	case "tab", "down":
		lp.focus = (lp.focus + 1) % len(fs)
		lp.replaceOnType = true
		lp.errMsg = ""
		return
	case "shift+tab", "up":
		lp.focus = (lp.focus - 1 + len(fs)) % len(fs)
		lp.replaceOnType = true
		lp.errMsg = ""
		return
	}

	f := lp.currentField()
	switch f {
	case lfLang:
		if k == "left" || k == "right" || k == "space" {
			if lp.lang == LangZH {
				lp.lang = LangEN
			} else {
				lp.lang = LangZH
			}
		}
		return
	case lfMode:
		if k == "left" {
			lp.modeIdx = (lp.modeIdx - 1 + len(allModes)) % len(allModes)
		} else if k == "right" || k == "space" {
			lp.modeIdx = (lp.modeIdx + 1) % len(allModes)
		}
		return
	case lfOutA:
		if k == "left" || k == "right" || k == "space" {
			lp.manualYesA = !lp.manualYesA
		}
		return
	case lfOutB:
		if k == "left" || k == "right" || k == "space" {
			lp.manualYesB = !lp.manualYesB
		}
		return
	case lfStrats:
		switch k {
		case "1":
			lp.enNRYes = !lp.enNRYes
		case "2":
			lp.enNRNo = !lp.enNRNo
		case "3":
			lp.enNRConv = !lp.enNRConv
		case "4":
			lp.enThresh = !lp.enThresh
		case "5":
			lp.enMaker = !lp.enMaker
		case "6":
			lp.enExtData = !lp.enExtData
		}
		return
	}

	target := lp.textTarget()
	if target == nil {
		return
	}
	switch k {
	case "ctrl+u":
		*target = ""
		lp.replaceOnType = false
	case "backspace":
		if lp.replaceOnType {
			*target = ""
		} else if len(*target) > 0 {
			*target = (*target)[:len(*target)-1]
		}
		lp.replaceOnType = false
	default:
		lp.appendText(target, msg.Key().Text)
	}
}

func (lp *launchpad) appendText(target *string, input string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return
	}
	clean := strings.Map(func(r rune) rune {
		if r < 33 || r > 126 {
			return -1
		}
		return r
	}, input)
	if clean == "" {
		return
	}
	if lp.replaceOnType {
		*target = ""
		lp.replaceOnType = false
	}
	if len(*target)+len(clean) <= 220 {
		*target += clean
	}
}

func (lp *launchpad) toUserConfig() storage.UserConfig {
	outA, outB := "No", "No"
	if lp.manualYesA {
		outA = "Yes"
	}
	if lp.manualYesB {
		outB = "Yes"
	}
	return storage.UserConfig{
		Language:             string(lp.lang),
		Mode:                 string(lp.mode()),
		Capital:              lp.capital,
		MaxTradeUSD:          lp.maxTrade,
		MinEdgeBps:           lp.minEdgeBps,
		FixedShares:          lp.fixedShares,
		MaxDailyLoss:         lp.maxDailyLoss,
		MaxOpenPositions:     lp.maxPositions,
		EnableNegRiskYes:     lp.enNRYes,
		EnableNegRiskNo:      lp.enNRNo,
		EnableNegRiskConvert: lp.enNRConv,
		EnableThreshold:      lp.enThresh,
		EnableMakerTaker:     lp.enMaker,
		EnableExternalData:   lp.enExtData,
		ManualSlugA:          lp.manualSlugA,
		ManualOutcomeA:       outA,
		ManualSlugB:          lp.manualSlugB,
		ManualOutcomeB:       outB,
		ManualPayout:         lp.manualPayout,
	}
}

func (lp *launchpad) buildEngineConfig() (execution.EngineConfig, error) {
	parsePos := func(name, val string) (decimal.Decimal, error) {
		d, err := decimal.NewFromString(strings.TrimSpace(val))
		if err != nil || !d.IsPositive() {
			return decimal.Zero, fmt.Errorf(lp.lang.T("%s 必须为正数", "%s must be positive"), name)
		}
		return d, nil
	}
	parseNonNeg := func(name, val string) (decimal.Decimal, error) {
		v := strings.TrimSpace(val)
		if v == "" {
			return decimal.Zero, nil
		}
		d, err := decimal.NewFromString(v)
		if err != nil || d.IsNegative() {
			return decimal.Zero, fmt.Errorf(lp.lang.T("%s 必须 >= 0", "%s must be >= 0"), name)
		}
		return d, nil
	}

	capDec, err := parsePos(lp.lang.T("虚拟本金", "Capital"), lp.capital)
	if err != nil {
		return execution.EngineConfig{}, err
	}
	maxTrade, err := parsePos(lp.lang.T("单笔上限", "Max Trade USD"), lp.maxTrade)
	if err != nil {
		return execution.EngineConfig{}, err
	}
	minEdge, err := parseNonNeg(lp.lang.T("最低净边际", "Min Edge bps"), lp.minEdgeBps)
	if err != nil {
		return execution.EngineConfig{}, err
	}
	fixedQ, err := parseNonNeg(lp.lang.T("固定份额", "Fixed Shares"), lp.fixedShares)
	if err != nil {
		return execution.EngineConfig{}, err
	}
	maxLoss, err := parsePos(lp.lang.T("日亏熔断", "Max Daily Loss"), lp.maxDailyLoss)
	if err != nil {
		return execution.EngineConfig{}, err
	}

	outA, outB := "No", "No"
	if lp.manualYesA {
		outA = "Yes"
	}
	if lp.manualYesB {
		outB = "Yes"
	}
	payout := decimal.NewFromInt(1)
	if lp.mode() == execution.ModeManualPaper {
		if strings.TrimSpace(lp.manualSlugA) == "" || strings.TrimSpace(lp.manualSlugB) == "" || lp.manualSlugA == lp.manualSlugB {
			return execution.EngineConfig{}, fmt.Errorf("%s", lp.lang.T("手动模式请填入两个不同的市场标识（按 Ctrl+F 搜索）", "Enter two different market slugs (press Ctrl+F to search)"))
		}
		payout, err = parsePos(lp.lang.T("每对最低兑付", "Payout Floor"), lp.manualPayout)
		if err != nil || payout.GreaterThan(decimal.NewFromInt(2)) {
			return execution.EngineConfig{}, fmt.Errorf("%s", lp.lang.T("每对最低兑付必须在 (0, 2] 之间", "Payout floor must be in (0, 2]"))
		}
	}

	return execution.EngineConfig{
		Mode: lp.mode(),
		Strategy: strategy.Config{
			EnableNegRiskYes:     lp.enNRYes,
			EnableNegRiskNo:      lp.enNRNo,
			EnableNegRiskConvert: lp.enNRConv,
			EnableThreshold:      lp.enThresh,
			EnableMakerTaker:     lp.enMaker,
			EnableExternalData:   lp.enExtData,
			MaxTradeUSD:          maxTrade,
			MinEdgeBps:           minEdge,
			FixedShares:          fixedQ,
		},
		Risk: execution.RiskConfig{
			InitialCapital:   capDec,
			MaxTradeUSD:      maxTrade,
			MinEdgeBps:       minEdge,
			FixedShares:      fixedQ,
			MaxDailyLoss:     maxLoss,
			MaxOpenPositions: lp.maxPositions,
			Cooldown:         20 * time.Second,
		},
		ManualSlugA:  strings.TrimSpace(lp.manualSlugA),
		ManualOutA:   outA,
		ManualSlugB:  strings.TrimSpace(lp.manualSlugB),
		ManualOutB:   outB,
		ManualPayout: payout,
		ObserveOnly:  lp.mode() == execution.ModeScanObserve,
	}, nil
}

func (lp *launchpad) render(width, height int) string {
	l := lp.lang
	boxW := min(96, max(54, width-4))
	var rows []string
	rows = append(rows, styleAccent.Render(l.T("PURE-GO POLYMARKET 量化套利终端 v2.0  ·  零 Python / 零 MCP 热路径",
		"PURE-GO POLYMARKET QUANT ARB TERMINAL v2.0  ·  ZERO PYTHON / ZERO MCP")))
	rows = append(rows, styleDim.Render(strings.Repeat("─", boxW-4)))

	chk := func(on bool, label string) string {
		if on {
			return styleGreen.Render("[x]" + label)
		}
		return styleDim.Render("[ ]" + label)
	}

	fs := lp.fields()
	for i, f := range fs {
		var label, val string
		switch f {
		case lfLang:
			label = l.T("界面语言 [←/→]", "Language [←/→]")
			val = "< " + l.T("简体中文", "English") + " >"
		case lfMode:
			label = l.T("运行模式 [←/→]", "Run Mode [←/→]")
			val = "< " + l.ModeName(lp.mode()) + " >"
		case lfCapital:
			label = l.T("初始资金 (USD)", "Initial Capital ($)")
			val = "$" + lp.capital
		case lfMaxTrade:
			label = l.T("单笔金额上限 (USD)", "Max Trade USD ($)")
			val = "$" + lp.maxTrade
		case lfMinEdge:
			label = l.T("最低净边际 (bps)", "Min Net Edge (bps)")
			val = lp.minEdgeBps + " bps"
		case lfFixedShares:
			label = l.T("份额模式 (0=动态最优)", "Shares (0=Dynamic)")
			if lp.fixedShares == "" || lp.fixedShares == "0" {
				val = "0 (" + l.T("动态最优求解", "Dynamic Optimal") + ")"
			} else {
				val = lp.fixedShares
			}
		case lfMaxDailyLoss:
			label = l.T("日亏熔断线 (USD)", "Daily Loss Stop ($)")
			val = "-$" + lp.maxDailyLoss
		case lfStrats:
			label = l.T("启用策略 [1-6 开关]", "Strategies [1-6]")
			val = strings.Join([]string{
				chk(lp.enNRYes, "1:NR-Y"),
				chk(lp.enNRNo, "2:NR-N"),
				chk(lp.enNRConv, "3:CONV"),
				chk(lp.enThresh, "4:MONO"),
				chk(lp.enMaker, "5:MK0%"),
				chk(lp.enExtData, "6:DATA"),
			}, " ")
		case lfManualA:
			label = l.T("市场 A [Ctrl+F搜索]", "Market A [Ctrl+F]")
			val = lp.manualSlugA
			if val == "" {
				val = styleDim.Render(l.T("<未选择>", "<empty>"))
			}
		case lfOutA:
			label = l.T("A 腿方向 [←/→]", "Leg A Side [←/→]")
			val = "< " + map[bool]string{true: "Yes", false: "No"}[lp.manualYesA] + " >"
		case lfManualB:
			label = l.T("市场 B [Ctrl+F搜索]", "Market B [Ctrl+F]")
			val = lp.manualSlugB
			if val == "" {
				val = styleDim.Render(l.T("<未选择>", "<empty>"))
			}
		case lfOutB:
			label = l.T("B 腿方向 [←/→]", "Leg B Side [←/→]")
			val = "< " + map[bool]string{true: "Yes", false: "No"}[lp.manualYesB] + " >"
		case lfPayout:
			label = l.T("每对最低兑付 ($)", "Min Payout / Pair")
			val = "$" + lp.manualPayout
		}

		line := padRight(label, 24) + "  " + val
		if i == lp.focus {
			rows = append(rows, styleAccent.Render("> ")+styleTitle.Render(line))
		} else {
			rows = append(rows, "  "+styleText.Render(line))
		}
		if f == lfMode {
			rows = append(rows, "  "+styleDim.Render(trunc(l.ModeHelp(lp.mode()), boxW-6)))
			if lp.mode() == execution.ModeLiveScan {
				rows = append(rows, "  "+styleYellow.Render(l.T("实盘凭证状态: ", "Live Env: ")+live.LoadFromEnv().StatusSummary()))
			}
		}
	}

	rows = append(rows, styleDim.Render(strings.Repeat("─", boxW-4)))
	if lp.errMsg != "" {
		rows = append(rows, styleYellow.Render("! "+lp.errMsg))
	}
	rows = append(rows, styleGreen.Render(l.T("[Enter] 启动终端  [↑/↓/Tab] 切换  [←/→] 选项  [Ctrl+F] 搜盘口  [L] 切换语言  [Esc] 退出",
		"[Enter] Launch  [↑/↓/Tab] Move  [←/→] Toggle  [Ctrl+F] Search  [L] Lang  [Esc] Quit")))

	boxH := min(max(len(rows)+2, 16), max(16, height-1))
	return strings.Join(drawBox(l.T("启动配置", "LAUNCHPAD"), rows, boxW, boxH, true), "\n")
}
