import type { Market } from "./types";
import { getTierForPrice } from "./calc";
import type { GlobalParams } from "./types";

const BACKEND_BASE = import.meta.env.VITE_BACKEND_BASE_URL || "http://localhost:8080";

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

  // 仅保留有 tier 的赛事
  return all.filter((m) => m.tier !== null);
}