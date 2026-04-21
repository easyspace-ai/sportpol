/** Parse numeric fields from CLOB JSON (strings or numbers). */
function num(v: unknown): number {
  if (v == null) return 0;
  if (typeof v === "number") return Number.isFinite(v) ? v : 0;
  const s = String(v).trim();
  if (!s) return 0;
  const n = parseFloat(s);
  return Number.isFinite(n) ? n : 0;
}

export type ClobOrderLike = Record<string, unknown>;

export function orderIdFromResponse(order: ClobOrderLike): string {
  const id =
    (order.orderID as string) ||
    (order.orderId as string) ||
    (order.id as string) ||
    "";
  return String(id).trim();
}

/**
 * Derive average fill price, shares and USDC cost from CLOB order response.
 * Aligns with Polymarket official「均价」「份额」「交易金额」when `price` + `size_matched` are present.
 */
export function parseMarketBuyFill(
  order: ClobOrderLike,
  requestedUsdc: number,
  fallbackPrice: number,
): { avgPrice: number; shares: number; costUsdc: number } {
  const sizeMatched = num(order.size_matched ?? order.sizeMatched);
  const priceRaw = num(order.price);
  const avgFromClob = priceRaw > 0 && priceRaw <= 1 ? priceRaw : 0;

  let shares =
    sizeMatched > 0
      ? sizeMatched
      : fallbackPrice > 0 && requestedUsdc > 0
        ? requestedUsdc / fallbackPrice
        : 0;

  let avgPrice = avgFromClob;
  if (avgPrice <= 0 && shares > 0 && requestedUsdc > 0) {
    avgPrice = requestedUsdc / shares;
  }
  if (avgPrice <= 0) {
    avgPrice = fallbackPrice;
  }

  let costUsdc = shares * avgPrice;
  if (sizeMatched > 0 && avgFromClob > 0) {
    shares = sizeMatched;
    avgPrice = avgFromClob;
    costUsdc = shares * avgPrice;
  }
  if (costUsdc <= 0 && requestedUsdc > 0) {
    costUsdc = requestedUsdc;
    if (shares <= 0 && avgPrice > 0) {
      shares = costUsdc / avgPrice;
    }
  }
  return { avgPrice, shares, costUsdc };
}
