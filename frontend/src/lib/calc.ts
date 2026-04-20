import type { GlobalParams, Market, PriceTier, TierConfig } from "./types";

export function getTierForPrice(price: number, tiers: TierConfig[]): PriceTier | null {
  const t = tiers.find((x) => price >= x.min && price <= x.max);
  return t ? t.id : null;
}

/**
 * 资金分配公式：
 *   tierBudget = totalAsset * dailyBudgetPct% * tier.allocPct%
 *   suggested  = tierBudget / 该区间内通过校验的赛事数
 */
export function computeSuggestedAmounts(
  markets: Market[],
  params: GlobalParams,
  totalAssetUSDC: number,
): Market[] {
  const dailyPool = totalAssetUSDC * (params.dailyBudgetPct / 100);

  const validByTier: Record<PriceTier, Market[]> = { A: [], B: [], C: [] };
  for (const m of markets) {
    if (!m.tier) continue;
    // 仅对「>50¢」一侧参与资金池分配与自动建议金额（胜负盘热门侧）
    if (!(m.midPrice > 0.5)) continue;
    if (m.spread > params.maxSpread) continue;
    validByTier[m.tier].push(m);
  }

  return markets.map((m) => {
    if (!m.tier) return { ...m, suggestedAmount: 0 };
    if (!(m.midPrice > 0.5)) return { ...m, suggestedAmount: 0 };
    const tier = params.tiers.find((t) => t.id === m.tier)!;
    const tierBudget = dailyPool * (tier.allocPct / 100);
    const cohort = validByTier[m.tier];
    const per = cohort.length > 0 ? tierBudget / cohort.length : 0;
    return { ...m, suggestedAmount: Math.round(per * 100) / 100 };
  });
}

export function passesDepthCheck(m: Market, params: GlobalParams): boolean {
  const need = (m.customAmount ?? m.suggestedAmount) * params.minDepthMultiplier;
  return m.askDepth >= need;
}

export function formatUSD(n: number): string {
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    maximumFractionDigits: 2,
  }).format(n);
}

export function formatPct(n: number, digits = 2): string {
  const sign = n > 0 ? "+" : "";
  return `${sign}${n.toFixed(digits)}%`;
}

export function formatPrice(n: number): string {
  return n.toFixed(3);
}

/** Polymarket NBA copy 习惯用美东开赛；与规则页「7:00PM ET」一致 */
export function formatNBATipOffET(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const s = new Intl.DateTimeFormat("zh-CN", {
    timeZone: "America/New_York",
    year: "numeric",
    month: "numeric",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    hour12: true,
  }).format(d);
  return `${s} ET`;
}