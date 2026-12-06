# Polymarket Pure-Go 套利与量化终端技术方案与验收 (v3.0)

入口：`cd polymarket_project && go run .`（历史采集分析：`go run . --analyze`）。使用说明见 [README](README.md)。当前版本已完成 **Phase 1 + Phase 2 + Phase 3 全部核心模块**。

## 模块总览（纯 Go 单二进制）

```text
polymarket_project/
├── main.go                    # 启动入口 + --analyze 离线采集统计 CLI
└── internal/
    ├── polymarket/            # Gamma 平衡事件发现（65% NegRisk + 35% 阈值/宏观/天气）、CLOB REST /books、WS + RTT
    ├── orderbook/             # 线程安全实时内存订单簿 + 纸面深度扣减
    ├── strategy/              # Decimal 吃单与公式扣费、动态最优份额、NR-YES / NR-NO / NR-CONV / MONO / MK-HYB(0% Maker)
    ├── live/                  # 纯 Go secp256k1/keccak256 CLOB V2&V1 EIP-712 签名、L2 HMAC 鉴权、CTF & NegRiskAdapter ABI 编码
    ├── feeds/                 # Binance 现货 + Deribit DVOL Black-Scholes 定价、Open-Meteo 天气高斯定价、RSS 快讯防撞盾
    ├── advisor/               # 异步离线规则审计器（零成本 UMA 陷阱启发式 + 可选 OpenAI 兼容 LLM）
    ├── execution/             # 并发 FOK / 两阶段 Maker-Taker 执行器、Paper & Live 路由、多仓位账本与日亏熔断
    ├── storage/               # data/config.json、trades.jsonl、opportunities.jsonl 与 Telemetry 分析器
    └── tui/                   # 彭博风格 4 区看板（机会榜 + 多腿深度 + 日志/成交/快讯AI 三标签 + 弹窗搜索/热调参数）
```

## Phase 3 核心工程实现

1. **Maker-Taker 0% 费率混合引擎 (`MK-HYB`)**：针对被 Taker 费率吞噬的近失机会，在高费率或宽点差腿挂 `POST_ONLY` 限价单（\$0 Maker 费），仅当被动腿真实成交后再并发 FOK 吃其余腿；超时无成本撤单，避免提前承担单腿敞口。
2. **纯 Go 实盘签名与链上合约层 (`internal/live/`)**：
   - 支持 **CLOB V2**（`CTFExchange V2: 0xE111180000d2663C0091e4f400237545B87B996B`、`NegRiskCTFExchange V2: 0xe2222d279d744050d28e00520010520000310F59`、`version: "2"`）与 **CLOB V1** 兼容。
   - 纯 Go `secp256k1` + `LegacyKeccak256` 签名与 ECDSA 公钥恢复自检，完整实现 `POLY_SIGNATURE` L2 Base64-URL HMAC-SHA256 鉴权与 `POST /order`、`POST /orders`、`DELETE /order`、`DELETE /cancel-all`。
   - 内置 Gnosis CTF `mergePositions`（selector `0x9e7212ad`）与 `NegRiskAdapter.convertPositions` / `mergePositions` 精确 ABI 编码与 `eth_call` 预检。
   - **安全硬护栏**：默认未武装，必须环境变量 `POLY_ENABLE_LIVE=true` 才允许解锁，支持 `POLY_DRY_RUN=true` 本地真签名预演与单腿金额硬上限（`POLY_MAX_ORDER_USD`）。
3. **外部硬数据与风控护盾 (`internal/feeds/`, `internal/advisor/`)**：
   - 后台异步运行（严禁进入订单簿热路径）：Binance/Deribit 现货+IV、Open-Meteo 天气预报、RSS 突发快讯 90 秒防穿仓撤单盾、离线 UMA 结算陷阱规则审计。

## 验收与置信度边界

- **高置信度已验证**：全部 6 个 Go 测试包（`orderbook`、`strategy`、`live`、`feeds`、`execution`、`tui`）通过 `go vet` 与 `go test -race`；EIP-712 V2/V1 签名公钥恢复、L2 HMAC 头、CTF/NegRisk ABI selector、Maker-Taker 解锁 `FEE_ERASED_EDGE`、离线并发成交与单腿熔断、以及真实 Polymarket 生产行情 22 秒端到端探针均通过。
- **仍需用户本机环境实测（不可替代）**：
  1. 真实钱包私钥与 Polymarket L2 API 凭证的实盘下单（建议先配 `POLY_DRY_RUN=true` 跑通，再用 \$50 小额实测）。
  2. 连续多小时/多天挂机采集 `data/opportunities.jsonl`，统计特定时间段内正价差出现频率、持续时长与 Maker 成交率。
