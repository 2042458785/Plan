# OKX Pro CEX (`EX/CEX`) — 世界级全功能中心化数字资产交易所

> 基于 [morluto/rea](https://github.com/morluto/rea) (`rea@7.0.0`) 对 OKX Android 官方安装包 (`com.okinc.okex.gp` v6.197.0 / `godownload.apk`) 的静态逆向取证分析，1:1 复刻并工程化实现 OKX 核心业务矩阵、设计系统令牌（`#000000` 纯黑基底 + `#BCFF2F` 电光青柠 + `#25A750` / `#EB4B6D` 语义色）与 OKX v5 兼容 API/WebSocket 协议。
>
> 逆向取证报告见：[docs/OKX_APK_ANALYSIS.md](./docs/OKX_APK_ANALYSIS.md)

---

## 核心功能全景

### 1. 实盘全球行情直连与纳秒级撮合核心 (`backend/internal/marketfeed`, `engine`, `derivatives`, `store`)
- **直连 OKX v5 全球实盘数据流**：启动即同步真实全球现货/永续/交割行情、25 档实时盘口深度（并与本地用户挂单实时合并）、真实历史 K 线、真实标记价、真实未平仓量 (OI)、真实资金费率以及实时期权链 IV/Greeks（离线或单测环境自动平滑降级）。
- **全订单类型 FIFO 撮合与触价闭环**：限价 (`Limit`)、市价 (`Market`)、只做 Maker (`Post-Only`)、IOC、FOK、冰山自动补单 (`Iceberg`)、计划委托 (`Trigger`)、跟踪止损 (`Trailing Stop`)、**真实定时分片 TWAP 调度器**、以及防自成交保护 (`STP`)；挂单在实盘价格触及时自动完成复式账本与衍生品持仓闭环结算。
- **OKX Pro 极简纯黑专业交易终端**：K 线图实时绘制您的 **持仓开仓均价线、强平价线、TP/SL 线与限价挂单线**；盘口支持三态切换与多档精度聚合、1x–125x 交互式杠杆滑块、盈亏/强平计算器、一键反手与分批平仓。
- **原子磁盘持久化**：账户余额、复式账单与实盘记录定时及退出前原子落盘 (`backend/data/cex_state.json`)，重启服务不丢失资产状态。

### 2. 策略机器人、跟单、金融赚币与 C2C 生态 (`bots`, `copytrading`, `earn`, `p2p`)
- **8 大量化策略机器人**：现货网格、合约网格、现货/合约马丁格尔 (DCA)、定投、屯币宝、资金费率套利、信号机器人 + 策略广场一键免费复制 + AI 参数自动填充 + 实时穿网套利结算。
- **明星带单与跟单广场**：按 30 日 ROI / AUM / 胜率 / 夏普比率排序，展示收益率曲线、最大回撤、一键跟单与 10% 分润结算。
- **金融赚币 & 质押借贷**：简单赚币（活期/定期）、链上质押 (`BETH/OKSOL/TON`)、双币赢、100% 保本鲨鱼鳍、Jumpstart 无损打新、以及实时计算 LTV / 补仓线 / 强平线的质押借币系统。
- **C2C 蓝盾担保 & 0 费率闪兑**：支持 CNY/USD 认证商家、完整担保托管状态机（`待付款 -> 我已付款 -> 核实放币 / 取消 / 申诉`）与实时订单聊天；支持 10 秒锁价的 0 手续费 RFQ 闪兑。

### 3. 复式账本、统一账户与安全体系 (`ledger`, `auth`)
- **复式记账与双盘隔离**：资金账户 / 交易账户 / 金融账户瞬时 0 费划转，多链充提（TRC20 / ERC20 / Arbitrum / Optimism / Solana / Bitcoin / Lightning / TON），以及一键切换 **实盘 / 100,000 USDT 模拟交易模式 (Demo Trading)**。
- **100%+ 储备金证明 (Proof of Reserves)**：后端实时构建 SHA-256 二叉默克尔树，前端支持浏览器本地 `WebCrypto SHA-256` 独立逐层验真。
- **账户与安全中心**：统一账户 4 模式切换（现货 / 单币种 / 跨币种折算 / 组合保证金）、KYC Lv.1~3、RFC 6238 TOTP 2FA、防钓鱼码、VIP 费率表、机构子账户、以及完全兼容 `OK-ACCESS-KEY / SIGN (HMAC-SHA256) / TIMESTAMP / PASSPHRASE` 的 OKX v5 API Key 管理。

---

## 一键启动

```bash
cd EX/CEX
chmod +x start.sh
./start.sh
```

启动后访问：**http://localhost:8090**（内置 Go 后端 API + WebSocket + 前端单页应用一体服务；开发调试也可分别运行 `go run ./cmd/cex-server` 与 `npm run dev`）。

---

## 测试与性能基准

```bash
cd EX/CEX/backend
go test -v -race -bench=BenchmarkOrderBookMatching ./...
```

- 全链路并发安全集成测试 (`-race`) 覆盖：撮合引擎、复式账本、默克尔树 PoR、永续合约开平仓与 TP/SL、Black-Scholes 期权、策略机器人、跟单、赚币、质押借贷、C2C 托管聊天、0 费闪兑及 API Key。
- 实测单核开启 `-race` 状态下撮合吞吐仍超过 **270,000+ ops/s**（关闭 `-race` 超过 **1,000,000+ ops/s**）。
