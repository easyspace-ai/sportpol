import { BACKEND_BASE } from "./polymarket";
import type { BackendPaperPosition } from "./polymarket";

async function errBody(res: Response): Promise<string> {
  const t = await res.text();
  try {
    const j = JSON.parse(t) as { error?: string };
    return j.error ?? t;
  } catch {
    return t || res.statusText;
  }
}

export interface PlaceOrderResult {
  orderID?: string;
  id?: string;
  status?: string;
  asset_id?: string;
  price?: string;
  size_matched?: string;
  original_size?: string;
  outcome?: string;
  [k: string]: unknown;
}

export async function getOrder(orderId: string): Promise<PlaceOrderResult> {
  const res = await fetch(`${BACKEND_BASE}/orders/${encodeURIComponent(orderId)}`);
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return (await res.json()) as PlaceOrderResult;
}

/** CLOB market BUY for USDC notional (mid/FOK path via backend). */
export async function placeMarketBuy(params: {
  tokenId: string;
  amountUsdc: number;
  idempotencyKey?: string;
  dryRun?: boolean;
}): Promise<PlaceOrderResult> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
  };
  if (params.idempotencyKey) {
    headers["Idempotency-Key"] = params.idempotencyKey;
  }
  const res = await fetch(`${BACKEND_BASE}/orders`, {
    method: "POST",
    headers,
    body: JSON.stringify({
      tokenId: params.tokenId,
      side: "BUY",
      amountUsdc: params.amountUsdc,
      // CLOB: 市价单必须为 FAK/FOK；与后端默认一致，此处显式写出便于排查
      orderType: "FAK",
      dryRun: params.dryRun ?? false,
    }),
  });
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return (await res.json()) as PlaceOrderResult;
}

/** PATCH global risk config (fractions 0–1). */
export async function patchRiskConfig(body: {
  defaultStopTrailPct?: number;
  globalTakeProfitPct?: number;
  minTickDebounceMs?: number;
}): Promise<{
  defaultStopTrailPct: number;
  globalTakeProfitPct: number;
  minTickDebounceMs: number;
}> {
  const res = await fetch(`${BACKEND_BASE}/risk/config`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return (await res.json()) as Promise<{
    defaultStopTrailPct: number;
    globalTakeProfitPct: number;
    minTickDebounceMs: number;
  }>;
}

/** Mark position manual_closed on server after selling. */
export async function closeBackendPosition(positionId: string): Promise<void> {
  const res = await fetch(
    `${BACKEND_BASE}/positions/${encodeURIComponent(positionId)}/close`,
    { method: "POST" },
  );
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
}

/** Register position for monitor / risk (fraction stopTrailPct e.g. 0.15 for 15%). */
export async function registerBackendPosition(body: {
  id?: string;
  marketId: string;
  eventId?: string;
  tokenId: string;
  shares: number;
  avgEntryPrice: number;
  costUsdc: number;
  stopTrailPct: number;
  outcomeLabel?: string;
  paper?: boolean;
}): Promise<BackendPaperPosition> {
  const res = await fetch(`${BACKEND_BASE}/positions`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      id: body.id,
      marketId: body.marketId,
      eventId: body.eventId,
      tokenId: body.tokenId,
      shares: body.shares,
      avgEntryPrice: body.avgEntryPrice,
      costUsdc: body.costUsdc,
      stopTrailPct: body.stopTrailPct,
      outcomeLabel: body.outcomeLabel?.trim(),
      paper: body.paper ?? false,
    }),
  });
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return (await res.json()) as BackendPaperPosition;
}

export async function marketSell(params: {
  tokenId: string;
  shares: number;
  dryRun?: boolean;
}): Promise<unknown> {
  const res = await fetch(`${BACKEND_BASE}/trading/market-sell`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      tokenId: params.tokenId,
      shares: params.shares,
      dryRun: params.dryRun ?? false,
    }),
  });
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return res.json();
}

/** Cancel all orders + market-sell. Prefer passing `sells` from UI so local positions match chain. */
/** Authenticated CLOB open + historical orders (see GET /data/orders). */
export async function fetchCLOBOrders(limit = 50): Promise<{
  data: PlaceOrderResult[];
  next_cursor?: string;
}> {
  const res = await fetch(`${BACKEND_BASE}/trading/orders?limit=${limit}`);
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return (await res.json()) as {
    data: PlaceOrderResult[];
    next_cursor?: string;
  };
}

/** Authenticated CLOB trades history. */
export async function fetchCLOBTrades(limit = 50): Promise<{
  data: CLOBTradeRow[];
  next_cursor?: string;
}> {
  const res = await fetch(`${BACKEND_BASE}/trading/trades?limit=${limit}`);
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return (await res.json()) as {
    data: CLOBTradeRow[];
    next_cursor?: string;
  };
}

export interface CLOBTradeRow {
  id?: string;
  price?: string;
  size?: string;
  side?: string;
  timestamp?: number;
  asset_id?: string;
  market?: string;
  status?: string;
}

export async function closeAllTrading(sells: { tokenId: string; shares: number }[]): Promise<unknown> {
  const res = await fetch(`${BACKEND_BASE}/trading/close-all`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(sells.length ? { sells } : {}),
  });
  if (!res.ok) {
    throw new Error(await errBody(res));
  }
  return res.json();
}
