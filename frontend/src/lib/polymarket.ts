import type { Market } from "./types";
import { getTierForPrice } from "./calc";
import type { GlobalParams } from "./types";
import { useWalletStore } from "./store";

export const BACKEND_BASE = import.meta.env.VITE_BACKEND_BASE_URL || "http://localhost:8080";

/** WebSocket base (http→ws, https→wss) for `/ws/board` live CLOB ticks. */
export function wsBoardURL(): string {
  const b = BACKEND_BASE.replace(/^https:\/\//i, "wss://").replace(/^http:\/\//i, "ws://");
  return `${b.replace(/\/$/, "")}/ws/board`;
}

/** WebSocket for `/ws/monitor` portfolio snapshots (same payload as GET /monitor/snapshot). */
export function wsMonitorURL(): string {
  const b = BACKEND_BASE.replace(/^https:\/\//i, "wss://").replace(/^http:\/\//i, "ws://");
  return `${b.replace(/\/$/, "")}/ws/monitor`;
}

interface HomeMarketItem {
  id: string;
  eventId?: string;
  question: string;
  league: "NBA" | "NCAAB";
  startTime: string;
  yesTokenId?: string;
  noTokenId?: string;
  openPrice: number;
  bestBid: number;
  bestAsk: number;
  midPrice: number;
  spread: number;
  bidDepth: number;
  askDepth: number;
  volume24h?: number;
  polymarketUrl?: string;
  chineseSubtitle?: string;
}

interface HomeMarketsResponse {
  success: boolean;
  data: {
    markets: HomeMarketItem[];
  };
  timestamp: string;
  cached: boolean;
}

/**
 * 拉取 Polymarket 中正在进行 / 即将开始的篮球类赛事行情。
 * 使用 gamma-api 公开只读接口。
 */
export async function fetchBasketballMarkets(
  params: GlobalParams,
  prevOpenPrices: Record<string, number> = {},
): Promise<Market[]> {
  const all: Market[] = [];

  for (const league of params.leagues) {
    const url = new URL(`${BACKEND_BASE}/api/home/markets`);
    url.searchParams.set("league", league);
    url.searchParams.set("status", "active");
    // Aligns date= filtering with poly-nba-markets when you pass `date` later.
    url.searchParams.set("tz_offset", String(new Date().getTimezoneOffset()));
    const res = await fetch(url.toString());
    if (!res.ok) {
      throw new Error(`backend markets fetch failed (${res.status})`);
    }
    const body = (await res.json()) as HomeMarketsResponse;
    if (!body.success) {
      throw new Error("backend markets response not successful");
    }
    for (const r of body.data.markets) {
      const mid = Number(r.midPrice) || 0;
      const bestBid = Number(r.bestBid) || Math.max(0, mid - 0.01);
      const bestAsk = Number(r.bestAsk) || Math.min(1, mid + 0.01);
      const spread = Number(r.spread) || Math.max(0, bestAsk - bestBid);
      const tier = getTierForPrice(mid, params.tiers);
      const open = prevOpenPrices[r.id] ?? (Number(r.openPrice) || mid);
      all.push({
        id: r.id,
        eventId: r.eventId,
        question: r.question,
        league: r.league,
        startTime: r.startTime ?? new Date().toISOString(),
        yesTokenId: r.yesTokenId,
        noTokenId: r.noTokenId,
        openPrice: open,
        bestBid,
        bestAsk,
        midPrice: mid,
        spread,
        bidDepth: Number(r.bidDepth) || 0,
        askDepth: Number(r.askDepth) || 0,
        volume24h: Number(r.volume24h) || 0,
        polymarketUrl: r.polymarketUrl,
        chineseSubtitle: r.chineseSubtitle,
        tier,
        suggestedAmount: 0,
      });
    }
  }

  // 保留全部 outcome，避免因 A/B/C 区间只命中一侧导致同场只剩一行
  return all;
}

// --- Paper trading (test tab) ---

export interface PaperOutcomeRef {
  tokenId: string;
  outcome: string;
}

export interface PaperResolvedMarket {
  marketId: string;
  question: string;
  outcomes: PaperOutcomeRef[];
}

export interface PaperResolveResponse {
  slug: string;
  eventId: string;
  title: string;
  markets: PaperResolvedMarket[];
}

export async function resolvePaperEvent(url: string): Promise<PaperResolveResponse> {
  const res = await fetch(`${BACKEND_BASE}/paper/resolve`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ url }),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((body as { error?: string }).error || `resolve failed (${res.status})`);
  }
  return body as PaperResolveResponse;
}

export interface BackendPaperPosition {
  id: string;
  marketId: string;
  eventId?: string;
  tokenId: string;
  shares: number;
  avgEntryPrice: number;
  costUsdc: number;
  stopTrailPct: number;
  outcomeLabel?: string;
  state: string;
  highWaterMark: number;
  monitoringActive: boolean;
  paper?: boolean;
}

export async function simulatePaperBuy(req: {
  marketId: string;
  eventId?: string;
  tokenId: string;
  usdc: number;
  stopTrailPct: number;
  arm: boolean;
}): Promise<BackendPaperPosition> {
  const res = await fetch(`${BACKEND_BASE}/paper/simulate-buy`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      marketId: req.marketId,
      eventId: req.eventId,
      tokenId: req.tokenId,
      usdc: req.usdc,
      stopTrailPct: req.stopTrailPct,
      arm: req.arm,
    }),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((body as { error?: string }).error || `simulate-buy failed (${res.status})`);
  }
  return body as BackendPaperPosition;
}

export interface MonitorSnapshotPositionRow {
  id: string;
  marketId: string;
  eventId?: string;
  tokenId: string;
  shares: number;
  costUsdc: number;
  stopTrailPct: number;
  outcomeLabel?: string;
  state: string;
  monitoringActive: boolean;
  highWaterMark: number;
  bid?: number;
  ask?: number;
  mid?: number;
  unrealizedMidUsdc: number;
  paper?: boolean;
}

export interface MonitorSnapshot {
  totalCostUsdc: number;
  totalMarkValueBid: number;
  unrealizedMidUsdc: number;
  unrealizedPctMid: number;
  globalTpThresholdUsdc: number;
  globalTpProgressPct: number;
  positions: MonitorSnapshotPositionRow[];
  risk: { defaultStopTrailPct: number; globalTakeProfitPct: number };
  timestamp: string;
}

export async function fetchMonitorSnapshot(): Promise<MonitorSnapshot> {
  const res = await fetch(`${BACKEND_BASE}/monitor/snapshot`);
  if (!res.ok) {
    throw new Error(`snapshot failed (${res.status})`);
  }
  return res.json() as Promise<MonitorSnapshot>;
}

export async function startMonitorFeed(): Promise<void> {
  const res = await fetch(`${BACKEND_BASE}/monitor/start`, { method: "POST" });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((body as { error?: string }).error || `monitor start failed (${res.status})`);
  }
}

export async function stopMonitorFeed(): Promise<void> {
  const res = await fetch(`${BACKEND_BASE}/monitor/stop`, { method: "POST" });
  if (!res.ok) {
    throw new Error(`monitor stop failed (${res.status})`);
  }
}

export async function armPosition(positionId: string): Promise<BackendPaperPosition> {
  const res = await fetch(`${BACKEND_BASE}/positions/${encodeURIComponent(positionId)}/arm`, {
    method: "POST",
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((body as { error?: string }).error || `arm failed (${res.status})`);
  }
  return body as BackendPaperPosition;
}

export async function fetchPositions(paper?: boolean): Promise<BackendPaperPosition[]> {
  const u = new URL(`${BACKEND_BASE}/positions`);
  if (paper === true) u.searchParams.set("paper", "true");
  if (paper === false) u.searchParams.set("paper", "false");
  const res = await fetch(u.toString());
  if (!res.ok) {
    throw new Error(`positions failed (${res.status})`);
  }
  return res.json() as Promise<BackendPaperPosition[]>;
}

// --- Backend trading accounts (JSON on server; LAN-only) ---

export interface BackendAccountView {
  id: string;
  label: string;
  eoaAddress: string;
  proxyWalletAddress?: string;
  isDefault: boolean;
  /** CLOB 现金（抵押） */
  usdcBalance: number;
  /** Data API 持仓价值合计 */
  portfolioValue: number;
  balanceNote: string;
  hasClobCredentials: boolean;
}

export interface AccountsListResponse {
  defaultId: string;
  accounts: BackendAccountView[];
}

export interface CreateBackendAccountRequest {
  label?: string;
  evmPrivateKey: string;
}

export async function fetchAccountsList(): Promise<AccountsListResponse> {
  const res = await fetch(`${BACKEND_BASE}/api/accounts`);
  if (!res.ok) {
    throw new Error(`accounts list failed (${res.status})`);
  }
  return res.json() as Promise<AccountsListResponse>;
}

/** Sync header / 资金池用的默认账户展示（失败时保留上次状态）。返回列表供下拉等使用。 */
export async function syncWalletFromBackend(): Promise<AccountsListResponse | null> {
  try {
    const data = await fetchAccountsList();
    const def = data.accounts.find((a) => a.isDefault) ?? data.accounts[0];
    if (def) {
      const raw = (def.proxyWalletAddress || def.eoaAddress || "").trim();
      const label = def.label?.trim() || null;
      useWalletStore.getState().setWallet({
        address: raw || null,
        accountId: def.id,
        accountLabel: label,
        usdcBalance: def.usdcBalance,
        portfolioValue: def.portfolioValue ?? 0,
        balanceNote: def.balanceNote?.trim() || null,
      });
    } else {
      useWalletStore.getState().disconnect();
    }
    return data;
  } catch {
    /* backend 不可达时不清空，避免闪烁 */
    return null;
  }
}

export async function createBackendAccount(
  req: CreateBackendAccountRequest,
): Promise<BackendAccountView> {
  const res = await fetch(`${BACKEND_BASE}/api/accounts`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((body as { error?: string }).error || `create account failed (${res.status})`);
  }
  return body as BackendAccountView;
}

export async function deleteBackendAccount(id: string): Promise<void> {
  const res = await fetch(`${BACKEND_BASE}/api/accounts/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((body as { error?: string }).error || `delete failed (${res.status})`);
  }
}

export async function setDefaultBackendAccount(id: string): Promise<void> {
  const res = await fetch(`${BACKEND_BASE}/api/accounts/${encodeURIComponent(id)}/default`, {
    method: "POST",
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((body as { error?: string }).error || `set default failed (${res.status})`);
  }
}