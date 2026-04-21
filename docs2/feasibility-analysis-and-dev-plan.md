# Polymarket 篮球半自动交易系统 — 可行性分析与开发计划

## 一、可行性分析

### 1.1 Polymarket API 可行性验证

#### 1.1.1 CLOB API（交易核心）

**结论：完全可行，API 成熟且文档完善。**

| 验证项 | 结果 | 说明 |
|--------|------|------|
| API 可用性 | ✅ 生产就绪 | `https://clob.polymarket.com`，2026 年仍在维护 |
| 订单类型 | ✅ 满足需求 | 支持 GTC（限价挂单）、FOK/FAK（市价即时成交） |
| 批量下单 | ✅ 原生支持 | 单次最多 15 笔订单 |
| 订单签名 | ✅ EIP-712 标准 | 前端签名 + 后端提交模式是官方推荐的架构 |
| WebSocket | ✅ 支持 | Market、User、Sports 三类频道，实时推送 |
| Go SDK | ✅ 可用 | 社区维护的 `polymarket-go-sdk`、`Polymarket-golang` 均为成熟项目 |

#### 1.1.2 Gamma API（赛事发现）

**结论：完全可行，无需认证。**

| 验证项 | 结果 | 说明 |
|--------|------|------|
| 赛事发现 | ✅ | `/events` 端点支持按标签、分类过滤 |
| 篮球过滤 | ✅ | 通过 `/tags` 和 `/sports` 获取篮球（NBA/NCAA）标签 ID |
| 公开访问 | ✅ | 无需认证，直接 GET 请求 |
| 限流 | ⚠️ 需注意 | 300 请求/10 秒，需实现退避重试 |

#### 1.1.3 篮球赛事特殊行为

**重要发现 — 需在设计中特别处理：**

- 比赛开始时，**所有未成交限价单会被 Polymarket 自动撤销**（清空整个订单簿）
- 可交易订单存在 **3 秒撮合延迟**
- 比赛开始时间可能变动，订单可能不会按预期被清理

### 1.2 架构可行性分析

#### 1.2.1 认证架构（关键发现 — 需优化）

**原始设计中的描述：**
> "私钥仅在浏览器端，后端只接收 signedOrder"

**实际 Polymarket 认证模型（两级认证）：**

```
L1 认证（私钥 → EIP-712 签名）
  ├── 用途 1: 派生 L2 API 凭据（apiKey + secret + passphrase）
  └── 用途 2: 签名订单载荷

L2 认证（HMAC-SHA256）
  ├── 提交已签名订单
  ├── 撤销订单
  ├── 查询余额/持仓
  └── 发送心跳（每 5-10 秒）
```

**问题：** 后端需要 L2 凭据才能提交订单、撤单、查询余额等。仅传 signedOrder 不够 — 还需要 5 个 `POLY_*` HTTP 头。

**优化方案：**

```
┌─────────── 前端（浏览器）───────────┐     ┌────── 后端（Go）──────┐
│                                      │     │                       │
│  1. 用户输入私钥（内存中）            │     │                       │
│  2. 用私钥通过 EIP-712 派生 L2 凭据   │────→│  3. 接收并在内存中     │
│     (apiKey, secret, passphrase)     │     │     存储 L2 凭据       │
│                                      │     │     （不落盘）         │
│  4. 用私钥签名订单                    │────→│  5. 用 L2 凭据 +      │
│     (EIP-712 签名)                   │     │     已签名订单提交     │
│                                      │     │     到 Polymarket      │
│  私钥始终留在前端 ✓                   │     │  无私钥 ✓              │
└──────────────────────────────────────┘     └───────────────────────┘
```

**安全评估：**
- 私钥仍然只在前端使用 ✅
- L2 凭据通过 localhost 传输（自用工具，可接受）✅
- L2 凭据不落盘，仅存内存 ✅
- L2 凭据即使泄露，也无法签名新订单（仍需 L1 签名），风险有限 ✅

#### 1.2.2 前端直连 Polymarket 的限制

**问题：** Polymarket CLOB API 不设 CORS 头，浏览器无法直接调用。

**结论：** 所有 Polymarket API 调用必须经过 Go 后端代理，这与原始设计一致。前端仅负责签名和 L2 凭据派生。

#### 1.2.3 心跳机制（新增需求）

**发现：** Polymarket 要求活跃会话每 5-10 秒发送心跳，否则所有挂单会被自动撤销。

**影响：** 后端监控引擎需集成心跳发送逻辑，在有活跃挂单时持续维持会话。

#### 1.2.4 前端 SDK 可用性

**问题：** `@polymarket/clob-client` TypeScript SDK 主要面向 Node.js，浏览器兼容性不确定。

**方案：** 前端使用 `ethers.js` v5/v6 直接实现 EIP-712 签名和 L2 凭据派生，参考官方 SDK 源码中的签名逻辑。这是更可控的方案。

### 1.3 技术栈可行性

| 组件 | 选型 | 可行性 | 风险 |
|------|------|--------|------|
| Go 1.22+ / Gin | 后端框架 | ✅ 成熟稳定 | 无 |
| GORM + SQLite | 数据持久化 | ✅ 轻量级，适合自用 | WAL 模式需在初始化时设置 |
| React 18 + Vite 5 | 前端框架 | ✅ 生态成熟 | 无 |
| TypeScript | 类型安全 | ✅ | 无 |
| Tailwind CSS | 样式 | ✅ | 无 |
| ethers.js | 签名库 | ✅ 浏览器原生支持 | 需自行实现 Polymarket 签名逻辑 |
| Zustand | 状态管理 | ✅ 轻量，适合中等复杂度 | 无 |
| WebSocket | 实时通信 | ✅ Gorilla/ws 成熟 | 需实现重连逻辑 |
| polymarket-go-sdk | Go SDK | ⚠️ 社区维护 | 需评估代码质量和维护状态 |

### 1.4 风险评估

| 风险 | 等级 | 缓解措施 |
|------|------|---------|
| Go SDK 质量不确定 | 中 | 先评估 SDK 代码质量；备选方案：直接封装 HTTP 客户端 |
| L2 凭据派生逻辑复杂 | 中 | 参考官方 TypeScript SDK 源码实现 |
| Polymarket API 变更 | 低 | API 文档完善，有 changelog；社区活跃 |
| 篮球赛事时间变动 | 低 | 监控引擎需处理时间偏移场景 |
| 网络不稳定导致止损延迟 | 中 | 本地 SQLite 持久化状态 + 指数退避重试 |
| 心跳中断导致挂单被撤 | 中 | 后端持续心跳 + 断线检测告警 |

### 1.5 可行性结论

**项目整体可行性：✅ 可行**

核心链路（赛事发现 → 前端签名 → 后端提交 → 风控监控）技术上完全可行。主要调整点：

1. **认证架构**需增加 L2 凭据派生与传递环节（上文已给出优化方案）
2. **心跳机制**需作为后端必要组件纳入
3. **Go SDK** 需先评估质量，做好直接 HTTP 封装的备选

---

## 二、架构优化建议

### 2.1 认证流程优化（对比原始设计）

| 环节 | 原始设计 | 优化后 |
|------|---------|--------|
| 私钥位置 | 仅前端 | 仅前端（不变）|
| L2 凭据 | 未涉及 | 前端派生 → 传给后端内存存储 |
| 订单签名 | 前端签名 → 传 signedOrder | 前端签名 → 传 signedOrder（不变）|
| 订单提交 | 后端广播 | 后端用 L2 凭据提交（明确化）|
| 心跳维持 | 未涉及 | 后端自动维持 |

### 2.2 钱包余额查询优化

**原始设计：** 后端调用 Polymarket API 查余额。

**问题：** 需要 L2 认证。

**优化选项：**
- **方案 A（推荐）：** 后端使用 L2 凭据查询 Polymarket 余额端点
- **方案 B：** 后端通过 Polygon RPC 直接查询链上 USDC.e 余额（无需认证，但不含 Polymarket 内部余额）

**建议：** 方案 A，因为需要的是 Polymarket 账户内的可用余额，而非链上余额。

### 2.3 数据库 Schema 优化

建议增加以下字段/表：

```sql
-- user_configs 表增加
heartbeat_enabled  BOOLEAN DEFAULT true,  -- 是否启用心跳

-- 新增：会话状态表（内存中维护，不落盘，此处仅做记录）
-- L2 凭据存内存，不进数据库

-- positions 表增加
token_id     TEXT,     -- Polymarket token ID（下单必需）
tick_size    TEXT,     -- 市场 tick size
neg_risk     BOOLEAN,  -- 是否负风险市场

-- markets 表增加  
token_id_yes  TEXT,    -- YES outcome 的 token ID
token_id_no   TEXT,    -- NO outcome 的 token ID
tick_size     TEXT,    -- 市场 tick size
neg_risk      BOOLEAN, -- 是否负风险市场
slug          TEXT,    -- 市场 slug（用于 URL）
```

### 2.4 前端签名模块设计优化

建议将 `useWallet.ts` 拆分为：

```
hooks/
├── useWallet.ts           # 私钥管理、地址派生
├── usePolymarketAuth.ts   # L2 凭据派生、会话管理
└── useOrderSigning.ts     # 订单 EIP-712 签名
```

---

## 三、开发计划

### 阶段 0：项目脚手架与基础设施

**目标：** 搭建可运行的前后端项目框架

| 序号 | 任务 | 涉及文件 | 依赖 |
|------|------|---------|------|
| 0.1 | Go 项目初始化（go mod、目录结构、main.go） | `backend/` | 无 |
| 0.2 | Gin 路由框架 + CORS 中间件 | `backend/api/router.go` | 0.1 |
| 0.3 | SQLite 初始化（WAL 模式）+ GORM AutoMigrate | `backend/db/db.go`, `backend/models/` | 0.1 |
| 0.4 | 环境变量加载 (.env) | `backend/config/config.go` | 0.1 |
| 0.5 | React + Vite + TypeScript 项目初始化 | `frontend/` | 无 |
| 0.6 | Tailwind CSS 配置 | `frontend/tailwind.config.ts` | 0.5 |
| 0.7 | Zustand store 基础结构 | `frontend/src/store/` | 0.5 |
| 0.8 | Axios 封装（统一错误处理、后端代理基地址） | `frontend/src/api/client.ts` | 0.5 |
| 0.9 | 页面布局骨架（AppShell） | `frontend/src/components/layout/` | 0.5, 0.6 |

### 阶段 1（P0）：核心交易链路

**目标：** 打通"私钥 → 签名 → 下单 → 持仓查询"核心闭环

#### 1A：钱包与认证

| 序号 | 任务 | 涉及文件 | 依赖 |
|------|------|---------|------|
| 1.1 | 前端私钥导入（内存管理、地址派生） | `frontend/src/hooks/useWallet.ts` | 0.5 |
| 1.2 | 前端 L2 凭据派生（EIP-712 签名 → derive API key） | `frontend/src/hooks/usePolymarketAuth.ts` | 1.1 |
| 1.3 | L2 凭据传递接口（前端 → 后端内存存储） | `backend/api/wallet.go`, 前端 API 层 | 1.2, 0.2 |
| 1.4 | 后端 Polymarket HTTP 客户端（含 L2 HMAC 签名、限流重试） | `backend/polymarket/client.go` | 1.3, 0.4 |
| 1.5 | 钱包余额查询（后端代理 Polymarket 余额端点） | `backend/api/wallet.go` | 1.4 |
| 1.6 | 钱包面板 UI（地址显示、余额、资金池计算） | `frontend/src/components/wallet/WalletPanel.tsx` | 1.1, 1.5 |

#### 1B：赛事发现

| 序号 | 任务 | 涉及文件 | 依赖 |
|------|------|---------|------|
| 1.7 | Gamma API 客户端（赛事拉取、篮球过滤） | `backend/polymarket/markets.go` | 0.4 |
| 1.8 | 赛事过滤逻辑（白名单、价格区间 50-80） | `backend/polymarket/markets.go` | 1.7 |
| 1.9 | 盘口查询（CLOB orderbook 接口，无需认证） | `backend/polymarket/markets.go` | 0.4 |
| 1.10 | 赛事列表 REST 接口 | `backend/api/markets.go` | 1.7, 1.8, 1.9 |
| 1.11 | 赛事表格 UI（含价格、价差、深度校验状态） | `frontend/src/components/markets/MarketTable.tsx` | 1.10 |

#### 1C：下单与持仓

| 序号 | 任务 | 涉及文件 | 依赖 |
|------|------|---------|------|
| 1.12 | 前端建议金额计算（区间分仓、均分逻辑） | `frontend/src/hooks/useConfig.ts`, UI 层 | 1.6, 1.11 |
| 1.13 | 前端入场校验（价差、深度、余额、重复） | `frontend/src/types/index.ts`, 买入逻辑 | 1.11 |
| 1.14 | 前端订单 EIP-712 签名 | `frontend/src/hooks/useOrderSigning.ts` | 1.1 |
| 1.15 | 后端订单提交接口（接收签名订单 + L2 提交） | `backend/api/orders.go`, `backend/polymarket/orders.go` | 1.4, 1.14 |
| 1.16 | 后端批量下单接口 | `backend/api/orders.go` | 1.15 |
| 1.17 | 持仓记录写入数据库 | `backend/models/position.go` | 1.15, 0.3 |
| 1.18 | 持仓列表查询接口 | `backend/api/positions.go` | 1.17 |
| 1.19 | 持仓列表 UI（实时盈亏显示） | `frontend/src/components/monitor/MonitorPanel.tsx` | 1.18 |

### 阶段 2（P1）：风控引擎

**目标：** 实现跟踪止损、全局止盈、实时推送

| 序号 | 任务 | 涉及文件 | 依赖 |
|------|------|---------|------|
| 2.1 | WebSocket 广播中心 | `backend/ws/hub.go` | 0.2 |
| 2.2 | 前端 WebSocket 连接与事件订阅 | `frontend/src/hooks/useWebSocket.ts` | 2.1 |
| 2.3 | 监控引擎主循环（goroutine、定时轮询价格） | `backend/monitor/engine.go` | 1.4, 2.1 |
| 2.4 | 心跳维持逻辑（集成到监控引擎） | `backend/monitor/engine.go` | 1.4 |
| 2.5 | 跟踪止损逻辑 | `backend/monitor/trailing_stop.go` | 2.3 |
| 2.6 | 止损执行（市价卖出 + 状态更新 + 日志 + WS 推送） | `backend/monitor/trailing_stop.go`, `backend/polymarket/orders.go` | 2.5, 1.15, 2.1 |
| 2.7 | 全局止盈计算（有效持仓汇总） | `backend/monitor/global_tp.go` | 2.3 |
| 2.8 | 全局止盈执行（撤单 → 全平 → 停止监控） | `backend/monitor/global_tp.go` | 2.7, 1.15, 2.1 |
| 2.9 | 单场卖出接口 | `backend/api/orders.go` | 1.15 |
| 2.10 | 一键全平接口 | `backend/api/orders.go` | 1.15 |
| 2.11 | 监控启动/停止接口 | `backend/api/positions.go` | 2.3 |
| 2.12 | 持仓汇总与全局止盈进度接口 | `backend/api/positions.go` | 2.7 |

### 阶段 3（P2）：体验完善

**目标：** 配置面板、告警、日志、统计

| 序号 | 任务 | 涉及文件 | 依赖 |
|------|------|---------|------|
| 3.1 | 全参数配置面板 UI | `frontend/src/components/config/ConfigPanel.tsx` | 0.9 |
| 3.2 | 参数读写 REST 接口 | `backend/api/config.go` | 0.3 |
| 3.3 | 确认弹窗组件（批量买入、全平、止盈） | `frontend/src/components/common/ConfirmDialog.tsx` | 0.5 |
| 3.4 | 声音提醒（Web Audio API beep） | `frontend/src/components/common/AlertToast.tsx` | 2.2 |
| 3.5 | 操作日志写入与查询 | `backend/models/trade_log.go`, `backend/api/` | 0.3 |
| 3.6 | 操作日志展示 UI | 前端组件 | 3.5 |
| 3.7 | 当日统计报表（盈亏汇总、止损次数等） | 前后端 | 1.18, 3.5 |
| 3.8 | 数据过期警告（价格获取失败时 UI 提示） | 前端组件 | 2.2 |
| 3.9 | 错误处理完善（下单失败标红 + 手动重试） | 前后端 | 1.15, 2.1 |

### 阶段间依赖关系

```
阶段 0（脚手架）
   │
   ├───→ 阶段 1A（钱包认证）──→ 阶段 1B（赛事）──→ 阶段 1C（下单持仓）
   │                                                      │
   │                                                      ↓
   └───────────────────────────────────────────→ 阶段 2（风控引擎）
                                                          │
                                                          ↓
                                                   阶段 3（体验完善）
```

### 关键里程碑

| 里程碑 | 完成标准 |
|--------|---------|
| M0 — 可运行骨架 | 前后端可启动，页面可访问，数据库可读写 |
| M1 — 核心链路打通 | 导入私钥 → 查余额 → 看赛事 → 买入 → 查持仓 全链路可运行 |
| M2 — 风控上线 | 止损/止盈自动执行，WebSocket 实时推送，可单场/全平 |
| M3 — 生产就绪 | 全参数可配置，异常处理完善，日志可查，统计可看 |

---

## 四、技术实现要点备忘

### 4.1 EIP-712 订单签名（前端）

Polymarket 的订单签名不同于认证签名。需参考 `@polymarket/clob-client` 源码中的 `order-builder` 模块，了解：
- 订单结构体字段（maker, taker, tokenId, makerAmount, takerAmount, side, feeRateBps, nonce, signer, expiration, signatureType）
- EIP-712 domain（name: "ClobAuthDomain"? 或 Exchange domain）
- 签名类型对照（EOA=0, POLY_PROXY=1, GNOSIS_SAFE=2）

### 4.2 Go 后端 HMAC 签名（L2 认证）

每个请求需构造 5 个 `POLY_*` HTTP 头：
```
POLY_ADDRESS:    签名者地址
POLY_SIGNATURE:  HMAC-SHA256(secret, timestamp + method + path + body)
POLY_TIMESTAMP:  UNIX 时间戳
POLY_API_KEY:    API Key
POLY_PASSPHRASE: Passphrase
```

### 4.3 SQLite WAL 模式

在 GORM 初始化后立即执行：
```go
db.Exec("PRAGMA journal_mode=WAL")
```

### 4.4 Polymarket Sports 市场特殊处理

- 比赛开始时所有限价单被自动撤销
- 可成交订单有 3 秒延迟
- 需在 UI 上明确提示这些行为
