package tui

import "Polymarket/internal/execution"

type Lang string

const (
	LangZH Lang = "zh"
	LangEN Lang = "en"
)

func (l Lang) T(zh, en string) string {
	if l == LangEN {
		return en
	}
	return zh
}

func (l Lang) ModeName(m execution.RunMode) string {
	switch m {
	case execution.ModeScanPaper:
		return l.T("全网扫描套利(模拟)", "Auto Scan Arb (Paper)")
	case execution.ModeScanObserve:
		return l.T("全网只读采集(观察)", "Live Scanner (Observe)")
	case execution.ModeManualPaper:
		return l.T("手动指定双腿(模拟)", "Manual Pair (Paper)")
	case execution.ModeLiveScan:
		return l.T("实盘小额套利($50护栏)", "Live Arb ($50 Guard)")
	case execution.ModeDemoArb:
		return l.T("多腿套利演示(离线)", "Demo: Multi-Leg Arb")
	case execution.ModeDemoLegging:
		return l.T("单腿风控演示(离线)", "Demo: Legging Unwind")
	default:
		return string(m)
	}
}

func (l Lang) ModeHelp(m execution.RunMode) string {
	switch m {
	case execution.ModeScanPaper:
		return l.T("纯 Go 直连 Polymarket WS，自动扫描低费率 NegRisk 多结果篮子与同事件阈值套利，动态算量+并发模拟成交。",
			"Direct Go WebSocket to Polymarket: scans low-fee NegRisk baskets & threshold monotonicity with dynamic sizing & parallel paper FOK.")
	case execution.ModeScanObserve:
		return l.T("纯 Go 实时监控全网机会与近失价差，只记录 telemetry 到 data/opportunities.jsonl，不模拟下单。",
			"Read-only live scanner logging real spreads & near-misses to data/opportunities.jsonl with zero simulated orders.")
	case execution.ModeManualPaper:
		return l.T("手动指定两个互补市场（支持 Ctrl+F 纯 Go 搜索）和每对最低兑付，实盘盘口模拟双腿套利。",
			"Manually pick two complementary markets (Ctrl+F pure-Go search) and payout floor for live paper execution.")
	case execution.ModeLiveScan:
		return l.T("真钱实盘模式：需环境变量 POLY_ENABLE_LIVE=true 及钱包/L2 凭证，支持 POLY_DRY_RUN=true 真实签名预演。",
			"Real funds mode: requires POLY_ENABLE_LIVE=true + wallet/L2 env vars (supports POLY_DRY_RUN=true real EIP-712 dry run).")
	case execution.ModeDemoArb:
		return l.T("内置 0% 费率 NegRisk 三腿 + 1% 阈值双腿模拟行情，立即体验动态算量、并发成交与合并记账。",
			"Offline demo with fluctuating 0%-fee 3-leg NegRisk & 1%-fee threshold books to verify parallel fills & merge PnL.")
	case execution.ModeDemoLegging:
		return l.T("故意触发第 3 腿 FOK 未成交，实测单腿敞口自动平仓止损、冷却计时与日亏熔断。",
			"Deliberately misses leg 3 FOK to verify immediate auto-unwind hedging, cooldown timer, and daily loss circuit breaker.")
	default:
		return ""
	}
}

func (l Lang) PhaseLabel(phase string) string {
	switch phase {
	case "STARTING":
		return l.T("启动中", "STARTING")
	case "SCANNING":
		return l.T("扫描中", "SCANNING")
	case "EXECUTING":
		return l.T("执行中", "EXECUTING")
	case "COOLDOWN":
		return l.T("冷却中", "COOLDOWN")
	case "PAUSED":
		return l.T("已暂停", "PAUSED")
	case "OBSERVE":
		return l.T("只读观察", "OBSERVE")
	case "CIRCUIT_STOP":
		return l.T("熔断停机", "CIRCUIT STOP")
	case "FEED_ERROR":
		return l.T("行情异常", "FEED ERROR")
	default:
		return phase
	}
}

func (l Lang) RejectLabel(code string) string {
	switch code {
	case "":
		return l.T("可执行", "EXEC")
	case "WAITING_BOOK":
		return l.T("等盘口", "WAIT")
	case "EMPTY_SIDE":
		return l.T("无挂单", "EMPTY")
	case "NEGATIVE_EDGE":
		return l.T("无正价差", "NEG_EDGE")
	case "FEE_ERASED_EDGE":
		return l.T("费率吞噬*", "FEE_EAT*")
	case "BELOW_MIN_EDGE":
		return l.T("低于阈值", "LOW_EDGE")
	case "INSUFFICIENT_DEPTH":
		return l.T("深度不足", "THIN")
	case "BELOW_1USD_MIN":
		return l.T("不足$1", "<$1_MIN")
	case "BELOW_MIN_SIZE":
		return l.T("低于最小量", "<MIN_Q")
	case "CAPITAL_LIMIT":
		return l.T("超单笔限额", "CAP_LIM")
	case "ADVISORY_EV":
		return l.T("外部定价参考", "DATA_EV")
	case "AI_RULE_RISK":
		return l.T("AI规则预警", "AI_RISK")
	case "NEWS_SHIELD":
		return l.T("快讯防撞盾", "NEWS_BLK")
	default:
		return code
	}
}

func (l Lang) TradeStatus(s string) string {
	switch s {
	case "MERGED":
		return l.T("已合并", "MERGED")
	case "HOLD_HEDGED":
		return l.T("对冲持仓", "HEDGED")
	case "UNWOUND_LOSS":
		return l.T("单腿平仓", "UNWOUND")
	case "HEDGE_FAILED":
		return l.T("平仓失败", "HEDGE_ERR")
	case "CANCELLED":
		return l.T("已撤单", "CANCELLED")
	default:
		return s
	}
}
