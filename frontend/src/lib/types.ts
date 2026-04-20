export type PriceTier = "A" | "B" | "C";

export interface TierConfig {
  id: PriceTier;
  label: string;
  min: number;
  max: number;
  allocPct: number; // 该价格区间占当日资金池比例
  defaultStopLoss: number; // 默认止损比例（针对该区间）
}

export interface GlobalParams {
  dailyBudgetPct: number; // 资产中拿出多少比例作为当日资金池
  globalTakeProfitPct: number; // 全局止盈比例
  defaultStopLossPct: number; // 默认止损（兜底）
  maxSpread: number; // 最大允许买卖价差
  minDepthMultiplier: number; // 深度需大于建议金额倍数
  refreshIntervalSec: number; // 行情刷新频率
  tiers: TierConfig[];
  leagues: ("NBA" | "NCAAB")[];
}

export interface Market {
  id: string;
  /** Gamma event id；用于合并同一场胜负盘两行 */
  eventId?: string;
  question: string; // 赛事描述
  league: "NBA" | "NCAAB";
  startTime: string; // ISO
  yesTokenId?: string;
  noTokenId?: string;
  openPrice: number; // 开盘价（首次拉取记录）
  bestBid: number;
  bestAsk: number;
  midPrice: number;
  spread: number;
  bidDepth: number; // USDC
  askDepth: number;
  /** 近 24h 成交量（USDC，来自 Gamma；与深度二选一排序用） */
  volume24h?: number;
  /** Polymarket 赛事页 */
  polymarketUrl?: string;
  /** 中文对阵，如「尼克斯 vs 老鹰」 */
  chineseSubtitle?: string;
  tier: PriceTier | null;
  suggestedAmount: number; // 建议买入金额（USDC）
  customAmount?: number; // 用户覆盖
  customStopLoss?: number; // 用户覆盖止损
}

export type MarketsSortKey = "start" | "open" | "depth" | "volume";
export type MarketsSortDir = "asc" | "desc";

export type PositionStatus = "pending" | "bought" | "stopped" | "sold";

export interface Position {
  marketId: string;
  /** CLOB token id for this outcome (Polymarket BUY target) */
  tokenId?: string;
  question: string;
  league: "NBA" | "NCAAB";
  tier: PriceTier;
  side: "YES" | "NO";
  entryPrice: number;
  currentPrice: number;
  highWaterMark: number; // 历史最高价
  amountUSDC: number;
  shares: number;
  stopLossPct: number;
  status: PositionStatus;
  pnl: number;
  pnlPct: number;
  createdAt: number;
}

export interface WalletState {
  address: string | null;
  privateKey: string | null; // 仅内存
  usdcBalance: number; // mock
}