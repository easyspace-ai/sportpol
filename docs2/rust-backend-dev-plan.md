# Polymarket 篮球半自动交易系统 — Rust 后端二次开发计划

> 基于 `polymarket-cli`（官方 Rust CLI）扩展为 HTTP/WebSocket 服务端，对接现有 `frontend` React 前端。

---

## 一、现状分析

### 1.1 已有资产

| 组件 | 状态 | 说明 |
|------|------|------|
| `polymarket-cli` | ✅ 可用 | 基于 `polymarket-client-sdk` (v0.4) 的 Rust CLI，已实现 Gamma API（赛事/市场）、CLOB API（价格/订单簿/下单/撤单/余额）、链上交互（approve/bridge/ctf）、EIP-712 签名与 L2 API Key 派生 |
| `frontend` | ✅ 可用 | React 18 + Vite + TypeScript + Tailwind + Zustand，完整 UI（钱包/配置/赛事/监控），已对接 Go 后端 API（当前不存在） |
| `docs` | ✅ 可用 | 需求文档 + 可行性分析，明确了认证架构、心跳机制、赛事过滤规则、风控逻辑 |

### 1.2 核心差距

`polymarket-cli` 是纯 CLI 工具，缺少以下系统级能力：

1. **HTTP Server** —— 前端需要 REST API（端口 6666）
2. **WebSocket** —— 实时推送价格更新、止损/止盈触发事件
3. **SQLite 持久化** —— 配置、持仓、日志、赛事缓存
4. **后台监控引擎** —— 定时轮询价格、跟踪止损、全局止盈、心跳维持
5. **篮球赛事过滤与区间分仓** —— 业务逻辑层

### 1.3 关键架构发现（来自可行性分析）

- **Polymarket CLOB API 不设 CORS**，浏览器无法直连，所有 CLOB 调用必须经过后端代理
- **两级认证**：
  - L1：私钥 EIP-712 签名 → 派生 L2 凭据（apiKey / secret / passphrase）
  - L2：HMAC-SHA256 签名请求头（`POLY_*`）
- **私钥绝不上传后端**：前端保留私钥，仅将 L2 凭据传至后端**内存存储**
- **心跳机制**：活跃会话需每 5–10 秒发送心跳，否则挂单被自动撤销
- **比赛开始时所有限价单自动撤销**：需在 UI 和后端处理此行为

---

## 二、架构方案

### 2.1 总体设计

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              Browser (Frontend)                             │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────────────────────┐  │
│  │ 私钥内存管理 │  │ EIP-712 签名 │  │ L2 凭据派生 → 传给后端内存存储      │  │
│  │ useWallet   │  │ useWallet   │  │ sendCredentials                     │  │
│  └─────────────┘  └─────────────┘  └─────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────────────────┘
                                      │
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Rust Backend (polymarket-cli)                       │
│  ┌───────────────────────────────────────────────────────────────────────┐  │
│  │  HTTP Server (axum)  —  Port 6666                                     │  │
│  │  ├── REST API  (/api/*)                                               │  │
│  │  └── WebSocket (/ws)  ← 实时推送价格/止损/止盈                        │  │
│  └───────────────────────────────────────────────────────────────────────┘  │
│  ┌───────────────────────────────────────────────────────────────────────┐  │
│  │  业务层                                                                │  │
│  │  ├── 赛事过滤引擎 (Gamma API → 篮球标签 → 价格区间 50-80)              │  │
│  │  ├── 区间分仓计算                                                      │  │
│  │  ├── 入场校验 (价差/深度/余额/重复)                                    │  │
│  │  └── 订单提交代理 (L2 HMAC → CLOB API)                                │  │
│  └───────────────────────────────────────────────────────────────────────┘  │
│  ┌───────────────────────────────────────────────────────────────────────┐  │
│  │  监控引擎 (tokio task)                                                 │  │
│  │  ├── 定时轮询持仓价格 (每 refresh_interval_sec 秒)                      │  │
│  │  ├── 跟踪止损检查 (高水位更新 → 触发市价卖出)                           │  │
│  │  ├── 全局止盈检查 (有效持仓汇总 → 达标全平)                             │  │
│  │  └── 心跳维持 (有活跃挂单时持续发送)                                    │  │
│  └───────────────────────────────────────────────────────────────────────┘  │
│  ┌───────────────────────────────────────────────────────────────────────┐  │
│  │  SQLite (rusqlite, WAL 模式)                                           │  │
│  │  ├── user_configs  (全局参数)                                          │  │
│  │  ├── positions     (持仓记录)                                          │  │
│  │  ├── trade_logs    (操作日志)                                          │  │
│  │  └── markets       (赛事缓存)                                          │  │
│  └───────────────────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────────────────┘
                                      │
                                      ▼
│                         Polymarket API (External)                           │
│  ├── Gamma API    (赛事发现, 无需认证)                                      │
│  └── CLOB API     (交易/订单簿/余额, 需 L2 HMAC)                            │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 2.2 与前端契约

前端已完整实现，后端 API 必须严格匹配前端 `src/api/client.ts` 和 `src/store/tradingStore.ts` 中的调用约定：

- Base URL: `/api`
- WebSocket: `/ws`
- 端口: `6666`（与 `frontend/vite.config.ts` 代理配置一致）
- CORS: 允许 `localhost:5173`（开发）及前端生产域名

---

## 三、技术选型

在 `polymarket-cli/Cargo.toml` 基础上新增以下依赖：

```toml
[dependencies]
# 已有核心依赖（保留）
polymarket-client-sdk = { version = "0.4", features = ["gamma", "data", "bridge", "clob", "ctf"] }
alloy = { version = "1.6.3", ... }
clap = { version = "4", features = ["derive"] }
tokio = { version = "1", features = ["rt-multi-thread", "macros", "sync", "time"] }
serde_json = "1"
serde = { version = "1", features = ["derive"] }
chrono = { version = "0.4", features = ["serde"] }
anyhow = "1"

# 新增：HTTP Server
axum = "0.8"
tower-http = { version = "0.6", features = ["cors", "fs"] }

# 新增：SQLite
rusqlite = { version = "0.34", features = ["bundled", "chrono", "serde_json", "uuid"] }

# 新增：直接 HTTP 调用（用于代理 /auth/api-key 等，若 SDK 不直接支持 L2 凭据初始化）
reqwest = { version = "0.12", features = ["json", "rustls-tls"] }

# 新增：配置与环境
dotenvy = "0.15"

# 新增：工具
uuid = { version = "1", features = ["v4", "serde"] }
tracing = "0.1"
tracing-subscriber = { version = "0.3", features = ["env-filter"] }
```

---

## 四、目录结构（新增/修改）

```
polymarket-cli/
├── Cargo.toml                          [修改] 新增依赖
├── .env.example                        [新增] 后端环境变量模板
├── src/
│   ├── main.rs                         [修改] 添加 Server Subcommand
│   ├── auth.rs                         [复用]  signer 解析与 L2 认证（CLI 保留）
│   ├── config.rs                       [复用]  配置文件管理（CLI 保留）
│   ├── commands/
│   │   ├── mod.rs                      [修改] 导出 server 模块
│   │   └── server.rs                   [新增]  `polymarket server` 子命令入口
│   ├── server/                         [新增模块] HTTP/WebSocket 服务端核心
│   │   ├── mod.rs                      启动 axum Server、绑定路由
│   │   ├── state.rs                    AppState：L2 凭据内存存储、DB 连接、WS sender
│   │   ├── error.rs                    统一错误类型与 JSON 响应格式
│   │   └── routes/
│   │       ├── mod.rs                  路由聚合（combine）
│   │       ├── wallet.rs               /wallet/* —— 凭据接收、余额查询、CLOB auth 代理
│   │       ├── config.rs               /config —— 全局参数读写
│   │       ├── markets.rs              /markets/* —— 赛事拉取、盘口查询
│   │       ├── orders.rs               /orders/* —— 买入/卖出/撤单
│   │       ├── positions.rs            /positions/*, /monitor/* —— 持仓与监控控制
│   │       └── ws.rs                   /ws —— WebSocket 连接管理
│   ├── db/                             [新增模块] SQLite 封装
│   │   ├── mod.rs                      连接池初始化、WAL 模式、迁移
│   │   ├── schema.rs                   表结构定义（SQL + Rust 类型）
│   │   └── crud.rs                     CRUD 封装（config/position/log/market）
│   ├── monitor/                        [新增模块] 风控监控引擎
│   │   ├── mod.rs                      引擎启动/停止/状态管理
│   │   ├── engine.rs                   主循环（定时器 + 价格轮询 + 事件分发）
│   │   ├── trailing_stop.rs            跟踪止损逻辑
│   │   ├── global_tp.rs                全局止盈逻辑
│   │   └── heartbeat.rs                CLOB 心跳维持
│   └── models/                         [新增模块] 共享数据结构
│       └── mod.rs                      Market, Position, UserConfig, TradeLog 等
└── data/                               [新增目录] SQLite 数据库文件
    └── .gitkeep
```

---

## 五、数据库 Schema（SQLite + rusqlite）

```sql
-- 启用 WAL 模式（在代码初始化时执行）
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

-- 全局参数（单行配置表）
CREATE TABLE IF NOT EXISTS user_configs (
  id                    INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  daily_fund_ratio      REAL    DEFAULT 0.20,
  stop_loss_pct         REAL    DEFAULT 0.10,
  global_tp_pct         REAL    DEFAULT 0.30,
  max_spread_cents      REAL    DEFAULT 2.0,
  min_depth_multiplier  REAL    DEFAULT 3.0,
  refresh_interval_sec  INTEGER DEFAULT 5,
  zone_a_min            REAL    DEFAULT 70,
  zone_a_max            REAL    DEFAULT 80,
  zone_a_ratio          REAL    DEFAULT 0.20,
  zone_b_min            REAL    DEFAULT 60,
  zone_b_max            REAL    DEFAULT 70,
  zone_b_ratio          REAL    DEFAULT 0.175,
  zone_c_min            REAL    DEFAULT 50,
  zone_c_max            REAL    DEFAULT 60,
  zone_c_ratio          REAL    DEFAULT 0.125,
  heartbeat_enabled     INTEGER DEFAULT 1,
  updated_at            DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 赛事缓存（每日拉取存储，供前端快速展示）
CREATE TABLE IF NOT EXISTS markets (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,
  start_time    DATETIME,
  open_price    REAL,
  current_price REAL,
  spread        REAL,
  depth_yes     REAL,
  depth_no      REAL,
  zone          TEXT,
  token_id_yes  TEXT,
  token_id_no   TEXT,
  tick_size     TEXT,
  neg_risk      INTEGER,
  slug          TEXT,
  fetched_at    DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 持仓记录
CREATE TABLE IF NOT EXISTS positions (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  market_id       TEXT    NOT NULL UNIQUE,
  market_name     TEXT    NOT NULL,
  outcome         TEXT    NOT NULL,         -- YES / NO
  open_price      REAL    NOT NULL,         -- 买入价（美分）
  amount_usdc     REAL    NOT NULL,         -- 投入金额
  shares          REAL    NOT NULL,         -- 份额数量
  stop_loss_pct   REAL    NOT NULL,         -- 本场止损比例
  high_watermark  REAL    NOT NULL,         -- 场内最高价（美分）
  current_price   REAL,
  status          TEXT    DEFAULT 'open',   -- open / stopped / closed / manual
  order_id        TEXT,
  token_id        TEXT,
  tick_size       TEXT,
  neg_risk        INTEGER,
  bought_at       DATETIME,
  closed_at       DATETIME,
  pnl_usdc        REAL    DEFAULT 0,
  created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
  updated_at      DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 操作日志
CREATE TABLE IF NOT EXISTS trade_logs (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  market_id   TEXT,
  action      TEXT,    -- BUY / SELL / CANCEL / STOP_LOSS / GLOBAL_TP
  detail      TEXT,    -- JSON
  status      TEXT,    -- ok / error
  created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 初始化默认配置
INSERT OR IGNORE INTO user_configs (id) VALUES (1);
```

---

## 六、API 路由设计（与前端严格对齐）

### 6.1 钱包 & 认证

| Method | Path | 说明 |
|--------|------|------|
| POST | `/api/wallet/clob/create-api-key` | 代理 CLOB `/auth/api-key`，接收前端 signature 转发 |
| POST | `/api/wallet/clob/derive-api-key` | 代理 CLOB `/auth/derive-api-key` |
| POST | `/api/wallet/credentials` | 接收 L2 凭据，后端内存存储（不落盘） |
| GET | `/api/wallet/status` | 返回连接状态与地址 |
| GET | `/api/wallet/balance` | 查询 USDC 余额（ collateral ） |

**L2 凭据内存存储结构（`server/state.rs`）：**
```rust
pub struct L2Credentials {
    pub api_key: String,
    pub secret: String,
    pub passphrase: String,
    pub address: String,        // signer address
    pub signature_type: u8,     // 0=EOA, 1=PROXY, 2=GNOSIS_SAFE
}

pub struct AppState {
    pub db: Arc<Mutex<rusqlite::Connection>>,
    pub l2_creds: Arc<RwLock<Option<L2Credentials>>>,
    pub ws_tx: broadcast::Sender<WSEvent>,
    pub monitor_handle: Arc<RwLock<Option<tokio::task::JoinHandle<()>>>>,
}
```

### 6.2 赛事

| Method | Path | 说明 |
|--------|------|------|
| GET | `/api/markets/tomorrow` | 拉取明日篮球赛事，按三区间过滤，盘口校验 |
| GET | `/api/markets/all` | 拉取未来赛事（fallback） |
| GET | `/api/markets/:id/book` | 查询指定 market 的订单簿（用于深度校验） |

**赛事过滤逻辑（后端实现）：**
1. 调用 `gamma::Client` 获取 events，按 tag 过滤 `basketball_nba` / `basketball_ncaa`
2. 提取每个 event 下的 markets，计算开盘价（YES token 的 midpoint）
3. 仅保留开盘价在 50–80 区间的 market
4. 调用 `clob::Client` 查询订单簿，计算 spread 和 depth
5. 标记 zone（A: 70-80, B: 60-70, C: 50-60）
6. 写入 `markets` 表缓存，返回前端

### 6.3 订单

| Method | Path | 说明 |
|--------|------|------|
| POST | `/api/orders/buy` | 单场限价买入（接收前端已签名订单 + 元数据） |
| POST | `/api/orders/buy-batch` | 批量买入（最多 15 笔） |
| POST | `/api/orders/sell` | 单场市价卖出 |
| POST | `/api/orders/sell-all` | 一键全部平仓 |
| DELETE | `/api/orders/cancel-all` | 撤销所有挂单 |

**买入请求体示例：**
```json
{
  "signedOrder": {
    "order": { ... },
    "signature": "0x...",
    "orderType": "GTC",
    "owner": "0x..."
  },
  "marketId": "12345",
  "marketName": "Lakers vs Warriors",
  "outcome": "YES",
  "openPrice": 72.5,
  "amountUsdc": 20.0,
  "shares": 0.27586,
  "stopLossPct": 0.10,
  "tokenId": "4833104333661...",
  "tickSize": "0.01",
  "negRisk": false
}
```

**后端处理流程：**
1. 校验 L2 凭据是否已设置
2. 用 L2 凭据 + HMAC 签名调用 CLOB `POST /order` 提交订单
3. 成功后写入 `positions` 表（状态 open）
4. 写入 `trade_logs` 表
5. 通过 WebSocket 广播 `order_filled`

> **注**：前端 `MarketTable.tsx` 中 `signedOrder` 目前传的是空对象 `{}`，这是占位符。实际运行时需要前端用 `ethers.js` 完成 EIP-712 订单签名，将完整的 `signedOrder` 传给后端。

### 6.4 持仓 & 监控

| Method | Path | 说明 |
|--------|------|------|
| GET | `/api/positions` | 持仓列表（含实时价格） |
| GET | `/api/positions/summary` | 总盈亏 & 全局止盈进度 |
| POST | `/api/monitor/start` | 启动风控监控引擎 |
| POST | `/api/monitor/stop` | 停止监控引擎 |
| GET | `/api/monitor/status` | 查询监控运行状态 |

### 6.5 配置

| Method | Path | 说明 |
|--------|------|------|
| GET | `/api/config` | 读取全局参数 |
| PUT | `/api/config` | 更新全局参数（即时生效，引擎每轮读取） |

### 6.6 WebSocket

```
ws://localhost:6666/ws
```

推送事件类型：

```rust
pub enum WSEvent {
    PriceUpdate { market_id: String, current_price: f64 },
    StopLossTriggered { market_id: String, price: f64 },
    GlobalTpTriggered,
    OrderFilled { market_id: String, order_id: String },
    HeartbeatWarning { message: String },
}
```

---

## 七、开发阶段

### 阶段 0：脚手架（M0 — 可运行骨架）

目标：前后端可启动，数据库可读写，API 可访问。

| # | 任务 | 文件 | 说明 |
|---|------|------|------|
| 0.1 | 新增 Cargo 依赖 | `Cargo.toml` | axum, tower-http, rusqlite, reqwest, dotenvy, uuid, tracing |
| 0.2 | 添加 `server` 子命令 | `src/main.rs`, `src/commands/server.rs` | `polymarket server --port 6666` |
| 0.3 | 搭建 axum Server 骨架 | `src/server/mod.rs` | 路由注册、CORS、静态文件服务（dev 时代理前端） |
| 0.4 | 共享状态 State | `src/server/state.rs` | AppState + L2Credentials 结构 |
| 0.5 | SQLite 初始化 | `src/db/mod.rs` | 连接、WAL 模式、建表 |
| 0.6 | 数据模型定义 | `src/models/mod.rs` | serde 序列化/反序列化 |
| 0.7 | 统一错误处理 | `src/server/error.rs` | `AppError` → JSON `{ "error": "..." }` |
| 0.8 | 日志与 tracing | `src/server/mod.rs` | `tracing_subscriber` 初始化 |

### 阶段 1：核心交易链路（M1 — 私钥 → 查余额 → 看赛事 → 买入 → 查持仓）

#### 1A：钱包与认证

| # | 任务 | 文件 | 说明 |
|---|------|------|------|
| 1.1 | CLOB Auth 代理端点 | `src/server/routes/wallet.rs` | POST `/wallet/clob/create-api-key` 和 `/derive-api-key`，用 reqwest 转发到 `https://clob.polymarket.com/auth/*`，接收前端 signature 原样转发 |
| 1.2 | L2 凭据接收 | `src/server/routes/wallet.rs` | POST `/wallet/credentials`，存入 `AppState.l2_creds` |
| 1.3 | 钱包状态查询 | `src/server/routes/wallet.rs` | GET `/wallet/status` |
| 1.4 | 余额查询 | `src/server/routes/wallet.rs` | GET `/wallet/balance`，用 L2 凭据 HMAC 签名调 CLOB `/balance`，返回 USDC collateral 余额 |
| 1.5 | HMAC 签名封装 | `src/server/clob_auth.rs` (或 inline) | 构造 `POLY_ADDRESS`, `POLY_SIGNATURE`, `POLY_TIMESTAMP`, `POLY_API_KEY`, `POLY_PASSPHRASE` |

> **SDK 认证策略**：先尝试用 `polymarket-client-sdk` 的 authenticated client 直接提交（如果 SDK 支持从凭据初始化）；若不支持，使用 reqwest + HMAC 手写提交。

#### 1B：赛事发现

| # | 任务 | 文件 | 说明 |
|---|------|------|------|
| 1.6 | Gamma 赛事拉取 | `src/server/routes/markets.rs` | 复用 `gamma::Client`，按 `basketball_nba` / `basketball_ncaa` tag 过滤 |
| 1.7 | 价格区间过滤 | `src/server/routes/markets.rs` | 调用 CLOB midpoint 获取 YES token 价格，保留 50–80 |
| 1.8 | 盘口校验 | `src/server/routes/markets.rs` | 调用 CLOB orderbook 计算 spread 和 depth |
| 1.9 | 赛事缓存写入 | `src/db/crud.rs` | 写入 `markets` 表 |
| 1.10 | REST 接口 | `src/server/routes/markets.rs` | GET `/markets/tomorrow`, `/markets/all`, `/markets/:id/book` |

#### 1C：下单与持仓

| # | 任务 | 文件 | 说明 |
|---|------|------|------|
| 1.11 | 单场买入 | `src/server/routes/orders.rs` | POST `/orders/buy`，接收 `signedOrder` + 元数据，提交 CLOB，写 position + log |
| 1.12 | 批量买入 | `src/server/routes/orders.rs` | POST `/orders/buy-batch`，循环提交（CLOB 单次上限 15） |
| 1.13 | 持仓查询 | `src/server/routes/positions.rs` | GET `/positions` |
| 1.14 | 持仓汇总 | `src/server/routes/positions.rs` | GET `/positions/summary` |
| 1.15 | 配置读写 | `src/server/routes/config.rs` | GET/PUT `/config` |

### 阶段 2：风控引擎（M2 — 止损/止盈自动执行，WebSocket 实时推送）

| # | 任务 | 文件 | 说明 |
|---|------|------|------|
| 2.1 | WebSocket 广播中心 | `src/server/routes/ws.rs` | axum WebSocket upgrade + broadcast channel |
| 2.2 | 监控引擎主循环 | `src/monitor/engine.rs` | tokio::time::interval 定时器，每 `refresh_interval_sec` 执行一轮 |
| 2.3 | 心跳维持 | `src/monitor/heartbeat.rs` | 有 open 持仓时，每 5–10 秒发送 CLOB 心跳 |
| 2.4 | 价格轮询 | `src/monitor/engine.rs` | 批量查询持仓 token 的 midpoint/price |
| 2.5 | 跟踪止损 | `src/monitor/trailing_stop.rs` | 更新 high_watermark，触发条件：current ≤ high × (1 − stop_loss_pct) |
| 2.6 | 止损执行 | `src/monitor/trailing_stop.rs` | 市价 FOK 卖出 → 更新 status=stopped → WS 推送 → 写 log |
| 2.7 | 全局止盈 | `src/monitor/global_tp.rs` | 仅统计 status=open 的持仓，触发条件：(value − cost)/cost ≥ global_tp_pct |
| 2.8 | 全局止盈执行 | `src/monitor/global_tp.rs` | cancel-all → sell-all (FOK) → 停止监控引擎 |
| 2.9 | 单场卖出 | `src/server/routes/orders.rs` | POST `/orders/sell` |
| 2.10 | 一键全平 | `src/server/routes/orders.rs` | POST `/orders/sell-all` |
| 2.11 | 撤单 | `src/server/routes/orders.rs` | DELETE `/orders/cancel-all` |
| 2.12 | 监控启停接口 | `src/server/routes/positions.rs` | POST `/monitor/start`, `/monitor/stop`, GET `/monitor/status` |

### 阶段 3：体验完善（M3 — 生产就绪）

| # | 任务 | 文件 | 说明 |
|---|------|------|------|
| 3.1 | 操作日志查询接口 | `src/server/routes/positions.rs` | GET `/logs` |
| 3.2 | 当日统计报表 | `src/server/routes/positions.rs` | GET `/stats/today` |
| 3.3 | 数据过期检测 | `src/monitor/engine.rs` | 价格获取失败时标记 stale，前端显示警告 |
| 3.4 | 指数退避重试 | `src/server/clob_client.rs` | API 429 时 1s→2s→4s 退避，最多 5 次 |
| 3.5 | 下单失败重试标记 | `src/server/routes/orders.rs` | error → trade_logs → 前端标红 |
| 3.6 | 静态文件服务 | `src/server/mod.rs` | release 模式 serve `frontend/dist`，单 binary 部署 |
| 3.7 | 环境变量模板 | `.env.example` | `PORT`, `DB_PATH`, `POLYMARKET_API_URL`, `ALLOWED_SPORTS` |

---

## 八、关键实现要点

### 8.1 L2 凭据与 HMAC 签名

前端已完成 L1 签名（`useWallet.ts`）。后端只需：

1. **代理 `/auth/api-key`**：将前端 payload `{ address, signature, timestamp, nonce }` 用 reqwest POST 到 `https://clob.polymarket.com/auth/api-key`
2. **存储凭据**：接收 `{ apiKey, secret, passphrase }` 存入 `RwLock<Option<L2Credentials>>`
3. **HMAC 签名**：每个认证请求构造
   ```
   timestamp = 当前 UNIX 时间戳（秒）
   message   = timestamp + method + requestPath + body
   signature = HMAC-SHA256(secret, message)
   Headers:
     POLY_ADDRESS:    address
     POLY_SIGNATURE:  signature (hex)
     POLY_TIMESTAMP:  timestamp
     POLY_API_KEY:    apiKey
     POLY_PASSPHRASE: passphrase
   ```

### 8.2 订单签名（前端完成，后端仅提交）

前端需用 `ethers.js` EIP-712 签名订单结构体：
- fields: `maker`, `taker`, `tokenId`, `makerAmount`, `takerAmount`, `side`, `feeRateBps`, `nonce`, `signer`, `expiration`, `signatureType`
- domain: Polymarket Exchange domain
- `signatureType`: EOA=0, POLY_PROXY=1, GNOSIS_SAFE=2

后端接收 `signedOrder` 后，直接用 L2 HMAC 提交到 CLOB `/order` 或 `/batch-order`。

### 8.3 监控引擎生命周期

```rust
// 启动时
let handle = tokio::spawn(async move {
    let mut interval = tokio::time::interval(Duration::from_secs(refresh_interval));
    loop {
        interval.tick().await;
        if !monitor_running.load(Ordering::SeqCst) { break; }
        
        // 1. 查询所有 open positions 的当前价格
        // 2. 更新 high_watermark
        // 3. 检查 trailing stop → 触发市价卖出
        // 4. 检查 global TP → 触发全平
        // 5. 发送心跳（如有挂单）
        // 6. WS 广播 price_update
    }
});
```

引擎每轮从数据库重新读取 `user_configs`，确保参数修改即时生效。

### 8.4 已止损仓位隔离

全局止盈计算 SQL：
```sql
SELECT SUM(amount_usdc) as total_cost,
       SUM(shares * current_price / 100) as total_value
FROM positions
WHERE status = 'open';
```

`stopped` / `closed` / `manual` 状态均不参与全局止盈计算。

### 8.5 赛事时间处理

- Gamma API 的 `start_time` 是 UTC，后端统一转为本地时间展示
- 比赛开始后（`start_time <= now`）启动该场的跟踪止损监控
- 比赛开始时 Polymarket 自动撤销所有限价单，后端需在日志中记录此行为

---

## 九、里程碑与验收标准

| 里程碑 | 验收标准 |
|--------|---------|
| **M0** | `cargo run -- server` 可启动，前端 `npm run dev` 可访问，数据库自动创建，API `GET /api/config` 返回默认配置 |
| **M1** | 前端导入私钥 → 查余额 → 拉赛事 → 调整金额 → 买入 → 持仓列表可见，全流程可运行 |
| **M2** | 启动监控后，模拟价格变动可触发止损/止盈，WebSocket 实时推送，可单场卖出和一键全平 |
| **M3** | 参数即时生效、日志可查询、统计报表展示、错误重试与标红、单 binary + 静态文件可部署 |

---

## 十、风险与缓解

| 风险 | 缓解措施 |
|------|---------|
| SDK 不支持直接用 L2 凭据构造 authenticated client | 使用 reqwest + HMAC 手写提交；SDK 仅用于未认证的 Gamma/只读 CLOB 接口 |
| Gamma API 限流 300/10s | 本地缓存 `markets` 表，避免重复拉取；指数退避 |
| 篮球赛事 tag 名称变化 | 将 allowed sports 写入 `.env`，可配置 |
| 订单签名格式不匹配 | 参考 `@polymarket/clob-client` 的 `order-builder` 源码，前端严格对齐 |
| 心跳中断导致挂单被撤 | 监控引擎集成心跳，断线时 WS 推送告警 |

---

## 十一、启动命令

```bash
# 开发模式（前后端分离）
cd polymarket-cli
cargo run -- server --port 6666

cd frontend
npm run dev        # Vite 代理 /api 和 /ws 到 localhost:6666

# 生产模式（单 binary serve 前端 dist）
cd polymarket-cli
cargo run --release -- server --port 6666 --static ../frontend/dist
```

---

*本计划作为二次开发的路线图，各阶段任务可按优先级逐步实施。*
