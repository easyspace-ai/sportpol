import type { GlobalParams } from "./types";

export const DEFAULT_PARAMS: GlobalParams = {
  dailyBudgetPct: 30,
  globalTakeProfitPct: 15,
  defaultStopLossPct: 20,
  maxSpread: 0.05,
  minDepthMultiplier: 3,
  refreshIntervalSec: 15,
  leagues: ["NBA", "NCAAB"],
  tiers: [
    { id: "A", label: "高赔率区间", min: 0.05, max: 0.25, allocPct: 50, defaultStopLoss: 30 },
    { id: "B", label: "中赔率区间", min: 0.25, max: 0.55, allocPct: 30, defaultStopLoss: 20 },
    { id: "C", label: "低赔率区间", min: 0.55, max: 0.85, allocPct: 20, defaultStopLoss: 15 },
  ],
};

export const STORAGE_KEY = "polymkt-bball-params-v1";