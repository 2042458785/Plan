# OKX Android APK (`godownload.apk`) REA 逆向分析与产品功能蓝图

> **分析工具**: [morluto/rea](https://github.com/morluto/rea) (`rea@7.0.0`, `decode-android-resources`, `analyze-javascript-application`) + `apktool 3.0.3` + `jadx 1.5.7`  
> **目标样本**: `/Users/ddy/Downloads/godownload.apk` (455 MB)  
> **解析身份**: `com.okinc.okex.gp` · **Version `6.197.0`** (`versionCode: 738877`, `minSdk: 24`, `targetSdk: 36`)

---

## 1. 逆向取证概览 (REA Evidence Summary)

1. **包结构与加固特征**
   - 原始 APK 包含 22,122 个归档项、67 个 DEX 文件（`classes.dex` ~ `classes67.dex`）、1,053 个 Android Activity、38,080 条本地化字符串资源、4,649 项设计系统色彩令牌。
   - APK 尾部采用 ZIP Central Directory 偏移混淆（反常规压缩校验保护），通过标准化 ZIP 重整后由 `rea decode-android-resources` 完整解码 `AndroidManifest.xml` 与 `resources.arsc`。
   - 内嵌原生核心库包括 `libOKCore.so` (272 MB ARM64 核心引擎)、`libgojni.so` (15 MB Go JNI 核心)、`liboksafe.so` (风控安全)、`libsqlcipher.so` (加密本地存储)。
   - 内嵌独立图表引擎 `assets/OKTradingView/`（38 个 JS/TS 桥接文件 + `charting_library`），通过 `rea analyze-javascript-application` 完成静态语义图重构。

2. **OKX v6.197.0 核心业务模块映射（来自 `AndroidManifest.xml` 1,053 Activities）**

| 模块域 | APK 包路径 | Activity 数 | 对应 CEX 核心能力 |
| :--- | :--- | ---: | :--- |
| 行情与 K 线 | `com.okinc.business.market`, `market.discover`, `kline.ui`, `kline.features` | 39+ | 自选/现货/永续/交割/期权/盘前行情、热榜、板块热力图、专业 K 线与深度图 |
| 核心交易与订单 | `com.okinc.business.trade`, `trade_ui.trading`, `trade_ui.order`, `trade_ui.positions`, `trade_ui.options`, `trade_ui.event_contract`, `business.premarket` | 35+ | 现货、杠杆、USDT/币本位永续、交割合约、欧式期权 T 型报价、事件合约、盘前交易、统一账户 |
| 策略机器人 | `com.okinc.tradingbot.impl` | 51 | 现货网格、合约网格、现货/合约马丁格尔 (DCA)、定投、屯币宝、套利、信号策略、策略广场 |
| 跟单生态 | `com.okinc.oktradingeco.impl` | 31 | 带单员排行榜、夏普/回撤/胜率指标、定额/比例跟单、分润结算 |
| 金融与赚币 | `com.okinc.business.invest_biz`, `business.cedefi` | 15+ | 简单赚币（活期/定期）、链上质押、双币赢、鲨鱼鳍、借贷 (Crypto Loans)、Jumpstart |
| C2C / 买币与支付 | `com.okinc.p2p.dynamic_impl`, `buysell.ui`, `okx.payment`, `okdebitcard.feature` | 106+ | 快捷买币、C2C 自选区担保托管订单状态机、订单实时聊天、支付方式管理 |
| 资产与资金账本 | `com.okinc.assets.feature`, `trade_ui.assets`, `okassetslite.impl` | 58+ | 总资产概览、资金/交易/金融账户、瞬时免费划转、多链充提、复式账单、储备金证明 (PoR) |
| 账户安全与 API | `com.okinc.account.dynamic`, `auth.impl`, `ok_kyc_core`, `broker.biz` | 90+ | 注册登录、模拟交易模式、TOTP 2FA、防钓鱼码、KYC 分级、VIP 费率、子账户、OKX v5 API Key |
| 广场与快讯 | `com.okinc.planet.biz_content`, `biz_notifications` | 18+ | 市场快讯、巨鲸告警、社区动态与情绪指数 |

3. **图表协议与周期规格（取证自 `assets/OKTradingView/jsapi/`）**
   - K 线类型：`Spot (1)`, `Futures (2)`, `Swap (3)`, `Index (4)`, `Option (5)`
   - K 线粒度：`1s`, `1m`, `3m`, `5m`, `15m`, `30m`, `1H`, `2H`, `4H`, `6H`, `12H`, `1D`, `1W`, `1M`

4. **OKX v6.197.0 官方设计系统色值令牌（取证自 `res/values/colors.xml` & `values-night/colors.xml`）**
   - 纯黑基底 `Neutral200`: `#000000`，深层级 `Neutral190`: `#0D0D0D`，`BackgroundLv1_Dark`: `#121212`，`BackgroundLv2_Dark`: `#1A1A1A`，`BackgroundLv3_Dark`: `#242424`，`BackgroundLv4_Dark`: `#424242`
   - 边框与文字：`Neutral160`: `#383838`，`Neutral130`: `#5B5B5B`，`Neutral100`: `#808080`，`Neutral60`: `#B3B3B3`，`Neutral30`: `#E6E6E6`，`Neutral5`: `#FFFFFF`
   - 品牌电光青柠：`NeonLime10`: `#D5FF7D`，`NeonLime20`: `#BCFF2F`，`NeonLime30`: `#9FE212`，`NeonLime40`: `#7EBA00`
   - 涨跌语义色：上涨 `GoGreen500_Dark`: `#25A750` / `GoGreen500_Light`: `#31BD65`；下跌 `RubyRed500_Light`: `#EB4B6D` / `LiteRed500_Dark`: `#E64F40`

---

## 2. EX/CEX 世界级交易所系统架构

```text
EX/CEX/
├── backend/                          # Go 1.23 高性能交易所核心服务 (OKX v5 兼容 API + WebSocket)
│   ├── cmd/cex-server/               # 主入口：优雅启停、配置加载、持久化 WAL/快照
│   ├── internal/
│   │   ├── domain/                   # 领域模型：交易对、订单、成交、持仓、账本、策略、期权、P2P、Earn
│   │   ├── engine/                   # 内存纳秒级 FIFO 限价撮合引擎 + STP + 全订单类型 + 流动性做市商 + K线聚合
│   │   ├── derivatives/              # 标记/指数价、8h 资金费率、全/逐仓保证金、强平与保险基金、Black-Scholes 期权定价
│   │   ├── ledger/                   # 复式记账引擎、统一账户 4 模式、划转、多链充提、SHA-256 默克尔储备金证明 (PoR)
│   │   ├── bots/                     # 真实撮合策略机器人引擎（网格、马丁格尔、定投、屯币宝、套利、信号）
│   │   ├── copytrading/              # 带单员业绩引擎、实时跟单镜像与分润结算
│   │   ├── earn/                     # 简单赚币、链上质押、双币赢、鲨鱼鳍、质押借贷 (LTV)、Jumpstart
│   │   ├── p2p/                      # C2C 挂单池、担保托管状态机、实时聊天、闪兑 RFQ 报价锁价
│   │   ├── auth/                     # JWT 鉴权、TOTP 2FA、KYC、VIP 费率、子账户、OKX v5 HMAC-SHA256 API Key、模拟盘隔离
│   │   ├── ws/                       # 高并发 OKX v5 风格 WebSocket 广播中心
│   │   └── api/                      # 完整 REST API (/api/v5/...) + 中间件 + 单元测试
├── frontend/                         # React 19 + TypeScript + Vite + Tailwind + Lightweight Charts 专业交易终端
│   └── src/
│       ├── components/               # OKX 导航栏、实时 Ticker、专业 K 线、L2 盘口、下单面板、全弹窗组件
│       ├── pages/                    # 首页、行情、现货/合约交易、期权 T 型报价、闪兑、策略机器人、跟单、金融赚币、C2C 买币、资产与 PoR、个人安全与 API
│       ├── store/                    # 实时状态与 WebSocket 自动重连引擎、主题/语言/涨跌色/模拟盘切换
│       └── services/                 # 类型安全 REST & WS 客户端
├── docs/                             # 逆向报告与架构文档
└── start.sh                          # 一键构建与前后端联调启动脚本
```
