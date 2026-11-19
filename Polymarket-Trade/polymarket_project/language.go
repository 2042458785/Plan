package main

import "strings"

type uiLanguage uint8

const (
	chinese uiLanguage = iota
	english
)

func (l uiLanguage) text(zh, en string) string {
	if l == english {
		return en
	}
	return zh
}

var dashboardChinese = strings.NewReplacer(
	"STARTING", "正在启动",
	"IDLE", "等待信号",
	"A PENDING", "等待 A 腿成交",
	"B PENDING", "等待 B 腿成交",
	"HEDGING", "正在平掉单腿",
	"HEDGE FAILED", "单腿平仓失败",
	"COOLDOWN", "冷却中",
	"EXECUTION UNKNOWN", "成交结果待核对",
	"waiting for new session", "等待连接",
	"waiting for both books", "等待双腿盘口",
	"waiting for scan markets", "等待扫描市场",
	"market adapter does not support scanning", "行情适配器不支持自动扫描",
	"no executable complete-set opportunity", "本轮没有满足成交条件的组合",
	"no complete set meets quote checks", "暂无组合通过盘口、份额和金额检查",
	"scanning live complete sets", "正在扫描双边盘口",
	"complete set merged", "是/否已模拟合并",
	"pinned complete set unavailable", "暂时读不到本次交易的双边盘口",
	"complete-set market changed after quote", "报价后市场参数已变化",
	"complete-set price moved beyond quote", "报价后价格已超出限价",
	"complete-set pair verification expired", "两腿共同核验已失效，等待下一批盘口",
	"snapshot unavailable", "暂时读不到盘口",
	"market feed or trading unavailable", "行情断开或市场已停止交易",
	"exchange timestamps differ by 200ms or more", "两腿盘口时间相差至少 200 毫秒",
	"[LOCAL_TS] missing exchange timestamp", "[LOCAL_TS] 缺交易所时间戳",
	"stale order book", "盘口核验已过期，等待重新核验",
	"waiting for verified complete books", "等待完整盘口核验，暂不计算信号",
	"market stream heartbeat expired", "行情心跳已过期，等待恢复或按 R 重连",
	"observe only: verify settlement rules before simulating", "只观察模式，不模拟买入；交易需重启选真实盘口模拟",
	"new signals paused", "新信号已暂停",
	"waiting for outstanding execution", "正在等待本次成交确认",
	"a FOK unfilled; waiting for new quote", "A 腿无法全量成交，等待新报价",
	"paired position awaiting settlement", "双腿已买齐，等待结算；已实现盈亏暂不变化",
	"hedge failed; trading paused", "单腿平仓失败，已暂停新交易",
	"execution outcome unknown; reconciliation required", "成交结果不明，已暂停；需核对成交记录",
	"confirming B cancellation before hedge", "正在确认 B 腿已取消，再处理 A 腿",
	"market rules changed; review required", "市场规则已变化，请重新核对后启动",
	"Execution outcome unknown; restart only after reconciliation", "成交结果不明；核对记录后才能重新启动",
	"cooldown after hedge", "单腿平仓后冷却",
	"residual exposure below minimum order size; manual reconciliation required", "剩余单腿低于最小订单量，已暂停；需人工核对",
	"no positive net payout floor", "计入手续费后，最低兑付未超过成本",
	"order limits may exceed virtual balance", "按限价估算的最高成本可能超过余额",
	"order limits may erase quoted profit", "按限价估算的最高成本可能抵消报价利润",
	"net floor $", "估算最低净收益 $",
	"virtual balance insufficient", "虚拟余额不足",
	"invalid or unknown tick, minimum, or fee rate", "价格步长、最小份额或费率无效",
	"invalid market parameters or quantity below minimum", "市场参数无效或份额低于下限",
	"invalid, duplicate, or off-tick level", "盘口档位重复或价格精度无效",
	"market buy below $1", "买入金额低于 $1",
	"available B execution below $1", "B 腿当前可成交金额低于 $1",
	"B market parameters changed after quote", "报价后 B 腿的市场参数已变化",
	"insufficient depth", "盘口可成交份额不足",
	"missing current hedge book", "缺少最新平仓盘口",
	"Market rules changed; review again before restarting", "市场规则已变更，重新核对后再启动",
	"Market rules changed; new signals paused", "市场规则已变更，新信号已暂停",
	"Risk paused; reconnect to retry outstanding hedge", "风控已暂停，重连后可重试平仓",
	"New signals paused=true", "已暂停新信号",
	"New signals paused=false", "已恢复新信号",
	"MCP reconnect requested", "已请求重连",
	"MCP: DEAD", "模拟连接断开",
	"WS: DOWN", "行情断开",
	"Snapshot unavailable:", "暂时读不到盘口",
	"[LOCAL_TS] exchange timestamp missing; strategy skipped", "[LOCAL_TS] 缺交易所时间戳，已跳过本轮",
	"[SETTLED] pair realized", "[结算] 已实现盈亏",
	"[MERGED]", "[模拟合并]",
	"[SIGNAL] net floor=", "[信号] 最低净收益=",
	"[A FILL] shares=", "[A腿成交] 份额=",
	"[B FILL] shares=", "[B腿成交] 份额=",
	"[A REJECTED]", "[A腿未成交]",
	"[A UNFILLED] FOK cancelled; waiting for new quote", "[A腿未成交] 无法全量成交，等待新报价",
	"[B REJECTED]", "[B腿未成交]",
	"[B UNFILLED] FOK cancelled; waiting for hedge deadline", "[B腿未成交] 无法全量成交；到时平掉 A 腿",
	"[B UNCONFIRMED]", "[B腿未确认]",
	"[EXECUTION_UNKNOWN]", "[成交结果待核对]",
	"[HEDGE_LOSS] realized=", "[HEDGE_LOSS] 平仓盈亏=",
	"[HEDGE_FAILED] unpaired=", "[HEDGE_FAILED] 平仓失败，未配对份额=",
	"[COOLDOWN] trading suspended for 30s after hedge", "[冷却] 单腿平仓后暂停新交易 30 秒",
	"confirmed_unpaired=", "已确认未配对=",
	"unpaired=", "未配对=",
	"remaining=", "剩余单腿=",
	"cost=", "成本=",
	"reason=", "原因=",
	"context deadline exceeded", "请求超时",
	"leg 1: ", "A 腿 ",
	"leg 2: ", "B 腿 ",
)

func (l uiLanguage) diagnostic(message string) string {
	if l == english {
		return message
	}
	return dashboardChinese.Replace(message)
}
