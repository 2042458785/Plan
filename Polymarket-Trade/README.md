# Polymarket Pure-Go 自动套利与量化终端 v3.0

纯 Go 单二进制直连 Polymarket Gamma API、CLOB REST、CLOB WebSocket 及 Polygon EIP-712 签名（**零 Python / 零 MCP 热路径**），集成 **NegRisk 多结果篮子套利**、**同事件阈值单调性套利**、**Maker-Taker 0% 手续费混合策略**、**Binance/Deribit 期权与 Open-Meteo 天气外部定价**、**突发快讯防撞撤单盾**、**异步 AI 规则审计** 与 **\$50 实盘安全护栏**。

## 快速启动

```bash
cd polymarket_project
go run .
```

查看历史采集的价差与成交统计摘要：

```bash
cd polymarket_project
go run . --analyze
```

## 运行模式

| 模式 | 说明 |
| --- | --- |
| **全网扫描套利(模拟)** | 纯 Go 直连 Polymarket 真实盘口，平衡扫描 2–10 腿低费率 NegRisk + 阈值事件，覆盖 `NR-YES`、`NR-NO`、`NR-CONV`、`MONO` 与 `MK-HYB`（0% Maker 费） |
| **全网只读采集(观察)** | 只读扫描全网真实盘口与外部定价偏差，自动将正价差与近失机会持久化写入 `data/opportunities.jsonl` |
| **手动指定双腿(模拟)** | 按 **Ctrl+F** 纯 Go 搜索并填入 A/B 两个市场与最低兑付，在真实盘口上模拟双腿执行 |
| **实盘小额套利(\$50护栏)** | 纯 Go CLOB V2/V1 EIP-712 签名 + L2 HMAC 鉴权下单（默认解除武装，须环境变量显式开启，支持 `POLY_DRY_RUN=true` 真签名预演） |
| **多腿套利演示(离线)** | 内置 0% 费率三腿 NegRisk + 1% 阈值模拟盘口，即刻验证动态算量、并发成交与合并记账 |
| **单腿风控演示(离线)** | 故意触发第 3 腿 FOK 失败，验证单腿敞口自动平仓止损、冷却计时与日亏熔断 |

## 核心策略与 Phase 3 扩展

1. **结构化套利（`NR-YES` / `NR-NO` / `NR-CONV` / `MONO`）**：严格剔除 `negRiskAugmented=true` 增广市场，精确按官方公式 `C × feeRate × p × (1-p)` 扣费，动态求解最优份额。
2. **Maker-Taker 0% 手续费混合（`MK-HYB`）**：自动识别被 Taker 手续费吞噬的 `FEE_ERASED_EDGE` 机会，在高费率/宽点差腿挂 `POST_ONLY` 限价单（\$0 手续费），成交后并发 FOK 吃其余腿。
3. **免费外部硬数据定价（`DATA-CR` / `DATA-WX`）**：后台每 25 秒拉取 Binance 现货 + Deribit DVOL（Black-Scholes 二元期权定价）与 Open-Meteo 气象预报（高斯温度分桶定价），在扫描榜输出参考期望收益。
4. **快讯防撞撤单盾 & 异步 AI 规则审计**：后台巡检 Fed/CoinDesk RSS（可通过 `NEWS_RSS_URLS` 扩展），突发关联消息自动激活 90 秒防穿仓护盾并取消被动挂单；规则审计器离线排查 UMA 争议陷阱（默认零成本启发式，配置 `AI_API_KEY` 可启用任意 OpenAI 兼容模型）。

## \$50 实盘环境变量配置（绝不写入仓库或 config.json）

```bash
export POLY_ENABLE_LIVE=true          # 显式解锁实盘模式
export POLY_DRY_RUN=true              # 建议先开 true：执行真实 EIP-712 签名校验但不广播下单
export POLY_PRIVATE_KEY=0x...         # Polygon 签名私钥
export POLY_FUNDER_ADDRESS=0x...      # 可选：Proxy/Safe 资金地址
export POLY_SIGNATURE_TYPE=0          # 0=EOA, 1=POLY_PROXY, 2=GNOSIS_SAFE
export POLY_API_KEY=...               # Polymarket CLOB L2 API Key
export POLY_API_SECRET=...            # Base64 L2 Secret
export POLY_API_PASSPHRASE=...        # L2 Passphrase
export POLY_EXCHANGE_VERSION=2        # 默认 2 (CLOB V2), 可设 1
export POLY_MAX_ORDER_USD=15          # 单腿硬金额上限
```

可选异步 AI 审计器环境变量：`AI_API_KEY`、`AI_API_BASE`（默认 OpenAI）、`AI_MODEL`（默认 `gpt-4o-mini`）、`NEWS_RSS_URLS`。

## 终端快捷键

| 快捷键 | 功能 |
| --- | --- |
| **↑ / ↓** / **← / →** | 在左侧实时机会榜中切换机会 / 切换右侧完整深度显示的腿 |
| **T** | 循环切换底部面板：**关键日志** → **成交明细表** → **快讯防撞盾 / AI 规则审计 / 外部现货定价** |
| **Ctrl+F** 或 **/** | 打开纯 Go 市场搜索弹窗（运行中可连续选两条腿动态加入监控配对） |
| **S** | 热调单笔上限、最低净边际、日亏熔断与 6 项策略开关（不清空账本） |
| **P** / **R** / **L** / **Q** | 暂停恢复 / 重连 WS / 中英文热切换 / 退出 |
