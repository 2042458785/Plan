# Polymarket Pure-Go 套利与量化终端技术方案与验收 (v2.0)

入口：`cd polymarket_project && go run .`。操作说明见 [README](README.md)。当前版本覆盖 **Phase 1 + Phase 2**（纯 Go 直连真实行情 + 多策略扫描 + 并发 FOK 模拟执行 + 彭博风格 TUI + JSONL 数据落盘）；不连接钱包、不提交真实链上订单。

## 架构与模块（零 Python / 零 MCP 热路径）

```text
Polymarket-Trade/
├── README.md
├── polymarket-taker-simulation-plan.md   # 本技术方案与验收
├── polymarket-trader-analysis.md         # @love_u_4ever 与 @balthazarpoly 链上研究
└── polymarket_project/
    ├── main.go                           # 入口：加载持久配置并启动 Bubble Tea v2
    ├── go.mod / go.sum                   # 纯 Go 依赖 (Bubble Tea v2, Lip Gloss v2, gorilla/websocket, decimal)
    └── internal/
        ├── polymarket/                   # Gamma 事件发现与搜索、CLOB REST /books、CLOB WebSocket + RTT
        ├── orderbook/                    # 线程安全内存订单簿（WS 增量不清空就绪态 + 纸面深度扣减）
        ├── strategy/                     # Decimal 吃单与费率公式、动态最优份额求解、NegRisk / 阈值单调性扫描器
        ├── execution/                    # 并发 FOK 执行器、多仓位账本、单腿自动平仓风控、日亏熔断与离线演示行情
        ├── storage/                      # data/config.json、data/trades.jsonl、data/opportunities.jsonl 持久化
        └── tui/                          # 启动配置页、4 区实时看板（机会榜+多腿深度+日志/成交表+护栏）与弹窗
```

## 核心策略与算账契约

1. **手续费公式**：采用 Polymarket 官方动态 Taker 公式 `C × feeRate × p × (1 - p)`（每档保留 5 位小数），费率直接读取 Gamma 实时 `feeSchedule`，未知费率市场一律拒绝参与。
2. **NegRisk 完整事件安全门禁**：
   - 严格剔除 `negRiskAugmented = true`、含 `negRiskOther` 占位符或存在未结算关闭腿的事件。
   - 已官方结算为 `No`（`YesPayout == 0`）的淘汰腿安全移出概率单纯形，避免误杀活跃事件。
   - 支持 **`NR-YES`**（全买 Yes 兑付 `$1`）、**`NR-NO`**（全买 No 兑付 `$(N-1)`）与 **`NR-CONV`**（买单腿 No 转换卖出其余 Yes 买盘）。
3. **同事件阈值与互补配对 (`MONO`)**：仅在相同事件、相同结算源（`resolutionSource`）与相同截止日（`endDate`）下自动配对互补门槛（`< X` vs `>= X`）或单调阶梯（`>= X` Yes + `>= Y` No，最低兑付 ≥ `$1`）。
4. **动态最优份额与费率标注**：遍历各腿累计深度断点与资金上限，自动求解净收益最大且满足单腿 ≥ `$1` 与 `minOrderSize` 的份额；若毛利为正但扣费转负，显式标出 `FEE_ERASED_EDGE`（提示 `$0` 费率 Maker 机会）。
5. **并发执行与单腿风控**：多腿并发提交 FOK；部分成交立即反向 FOK 平仓并记录平仓损益、触发冷却及日亏熔断。

## v2.0 验收记录

| 验证项 | 实测结果 |
| --- | --- |
| `go vet` + `go test -race` | `internal/orderbook`、`internal/strategy`、`internal/execution`、`internal/tui` 全部通过竞态测试，`go build` 通过 |
| 离线多腿套利演示 | `TestDemoArbExecutesAndRealizesProfit` 验证 0% 费率 3 腿 NegRisk 并发成交、原子模拟合并与正收益入账 |
| 离线单腿风控演示 | `TestDemoLeggingUnwindsAndTripsCircuitBreaker` 验证第 3 腿 FOK 失败后自动平仓、记录滑点亏损并触发日亏熔断 |
| 真实 Polymarket 12 秒生产探针 | `POLYMARKET_LIVE_TEST=1` 直连实测：`WS=true`、`Events=36`、`CleanNR=22`、`Books=278/486`、`Quoted=25`。最接近套利为 `Fed Decision in March?`（5 腿 `NR-NO`，成本 `$20.046` 兑付 `$20.00`，毛差 `-10.0 bps` / 净差 `-23.0 bps`） |

## 尚未完成（Phase 3 路线图）

1. **真实行情正价差连续捕获验证**：需在 `全网只读采集` / `全网扫描套利(模拟)` 下连续运行并分析 `data/opportunities.jsonl` 与 `data/trades.jsonl`。
2. **`$50` 实盘执行层**：接入 Polygon 钱包私钥（环境变量/加密 keystore）、CLOB L1/L2 鉴权与 EIP-712 批量下单（`POST /orders`）、链上 `CTF.mergePositions` 与 `NegRiskAdapter.convertPositions`。
3. **Maker-Taker / 轻量做市模式**：利用 `$0` Maker 费率捕获标黄的 `FEE_ERASED_EDGE` 机会。
4. **外部定价数据与异步 AI 插件**：NOAA 天气 / Binance 现货 / Deribit 期权定价对比、Tree News / X 突发快讯防穿仓撤单，以及异步 AI 结算规则审计与跨盘口配对发现。
