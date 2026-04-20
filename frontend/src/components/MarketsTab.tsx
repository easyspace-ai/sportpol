import { useEffect, useMemo, useState, type ReactNode } from "react";
import {
  ArrowDownUp,
  ChevronRight,
  LayoutGrid,
  Loader2,
  RefreshCw,
  ShoppingCart,
  Table2,
  XCircle,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import {
  useMarketStore,
  useParamsStore,
  usePositionsStore,
  useWalletStore,
} from "@/lib/store";
import { fetchBasketballMarkets } from "@/lib/polymarket";
import {
  computeSuggestedAmounts,
  formatNBATipOffET,
  formatPrice,
  formatUSD,
  passesDepthCheck,
} from "@/lib/calc";
import type { Market, MarketsSortDir, MarketsSortKey, PriceTier } from "@/lib/types";
import {
  baseMatchTitle,
  orderLegsForDisplay,
  outcomeShortLabel,
  sortGameRows,
  gameRowsByTier,
  type GameRow,
} from "@/lib/gameRows";
import { cn } from "@/lib/utils";

function TwoLineMetric({
  legs,
  renderLine,
}: {
  legs: Market[];
  renderLine: (m: Market) => ReactNode;
}) {
  const ordered = orderLegsForDisplay(legs);
  return (
    <div className="flex flex-col gap-1 text-right">
      {ordered.map((m) => (
        <div key={m.id} className="flex items-center justify-end gap-2 text-xs leading-tight">
          <span className="max-w-[100px] shrink truncate text-muted-foreground">{outcomeShortLabel(m)}</span>
          <div className="tabular-nums">{renderLine(m)}</div>
        </div>
      ))}
    </div>
  );
}

function PolymarketLink({ url }: { url?: string }) {
  if (!url) {
    return <span className="text-xs text-muted-foreground">—</span>;
  }
  return (
    <a
      href={url}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-0.5 text-xs font-medium text-primary hover:underline"
    >
      open market
      <ChevronRight className="size-3 shrink-0" aria-hidden />
    </a>
  );
}

export function MarketsTab() {
  const params = useParamsStore((s) => s.params);
  const wallet = useWalletStore();
  const { markets, openPrices, lastUpdated, loading, error, setMarkets, patchMarket, setLoading, setError } =
    useMarketStore();
  const { open: openPosition, positions } = usePositionsStore();

  const [refreshing, setRefreshing] = useState(false);
  const [sortKey, setSortKey] = useState<MarketsSortKey>("start");
  const [sortDir, setSortDir] = useState<MarketsSortDir>("asc");
  const [viewMode, setViewMode] = useState<"table" | "card">("table");

  const refresh = async () => {
    setRefreshing(true);
    setLoading(true);
    setError(null);
    try {
      const fresh = await fetchBasketballMarkets(params, openPrices);
      const withAmounts = computeSuggestedAmounts(fresh, params, wallet.usdcBalance);
      setMarkets(withAmounts);
    } catch (e) {
      setError((e as Error).message || "拉取行情失败");
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    if (markets.length === 0) refresh();
    const id = setInterval(refresh, params.refreshIntervalSec * 1000);
    return () => clearInterval(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [params.refreshIntervalSec]);

  // 重新计算建议金额（依赖参数 / 余额变化）
  const enriched = useMemo(
    () => computeSuggestedAmounts(markets, params, wallet.usdcBalance),
    [markets, params, wallet.usdcBalance],
  );

  const groupedGames = useMemo(() => {
    const g = gameRowsByTier(enriched);
    (["A", "B", "C"] as const).forEach((t) => {
      g[t] = sortGameRows(g[t], sortKey, sortDir);
    });
    return g;
  }, [enriched, sortKey, sortDir]);

  const hasDisplayRows = useMemo(
    () => (["A", "B", "C"] as const).some((t) => groupedGames[t].length > 0),
    [groupedGames],
  );

  const totalPlanned = enriched.reduce(
    (s, m) => s + (m.customAmount ?? m.suggestedAmount),
    0,
  );
  const heldIds = new Set(positions.filter((p) => p.status === "bought").map((p) => p.marketId));

  const buyMarket = (m: Market) => {
    const amount = m.customAmount ?? m.suggestedAmount;
    if (amount <= 0 || !m.tier) return;
    const tierCfg = params.tiers.find((t) => t.id === m.tier)!;
    const stopLoss = m.customStopLoss ?? tierCfg.defaultStopLoss;
    openPosition({
      marketId: m.id,
      tokenId: m.yesTokenId,
      question: m.question,
      league: m.league,
      tier: m.tier,
      side: "YES",
      entryPrice: m.bestAsk,
      currentPrice: m.bestAsk,
      highWaterMark: m.bestAsk,
      amountUSDC: amount,
      shares: amount / m.bestAsk,
      stopLossPct: stopLoss,
      status: "bought",
      pnl: 0,
      pnlPct: 0,
      createdAt: Date.now(),
    });
  };

  const buyAll = () => {
    for (const m of enriched) {
      if (heldIds.has(m.id)) continue;
      if (!passesDepthCheck(m, params)) continue;
      if (m.spread > params.maxSpread) continue;
      if ((m.customAmount ?? m.suggestedAmount) <= 0) continue;
      buyMarket(m);
    }
  };

  const defaultDirForSort = (k: MarketsSortKey): MarketsSortDir => (k === "start" ? "asc" : "desc");

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">明日篮球赛事</h2>
          <p className="text-xs text-muted-foreground">
            {lastUpdated ? `已更新 ${new Date(lastUpdated).toLocaleTimeString()}` : "尚未拉取"} ·
            自动刷新 {params.refreshIntervalSec}s · 联赛 {params.leagues.join(" / ")}
          </p>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          {enriched.length > 0 ? (
            <>
              <Select
                value={sortKey}
                onValueChange={(v) => {
                  const k = v as MarketsSortKey;
                  setSortKey(k);
                  setSortDir(defaultDirForSort(k));
                }}
              >
                <SelectTrigger className="h-9 w-[168px]">
                  <SelectValue placeholder="排序" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="start">开赛时间</SelectItem>
                  <SelectItem value="open">开盘价</SelectItem>
                  <SelectItem value="depth">订单深度（卖盘）</SelectItem>
                  <SelectItem value="volume">24h 成交量</SelectItem>
                </SelectContent>
              </Select>
              <Button
                type="button"
                variant="outline"
                size="icon"
                className="size-9 shrink-0"
                title={sortDir === "asc" ? "当前升序，点击切为降序" : "当前降序，点击切为升序"}
                onClick={() => setSortDir((d) => (d === "asc" ? "desc" : "asc"))}
              >
                <ArrowDownUp className="size-4" />
              </Button>
              <ToggleGroup
                type="single"
                value={viewMode}
                onValueChange={(v) => {
                  if (v === "table" || v === "card") setViewMode(v);
                }}
                variant="outline"
                size="sm"
                className="shrink-0"
              >
                <ToggleGroupItem value="table" aria-label="表格视图" className="gap-1 px-2.5">
                  <Table2 className="size-3.5" />
                  表格
                </ToggleGroupItem>
                <ToggleGroupItem value="card" aria-label="卡片视图" className="gap-1 px-2.5">
                  <LayoutGrid className="size-3.5" />
                  卡片
                </ToggleGroupItem>
              </ToggleGroup>
            </>
          ) : null}
          <Button variant="outline" size="sm" onClick={refresh} disabled={refreshing}>
            {refreshing ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <RefreshCw className="size-4" />
            )}
            刷新
          </Button>
        </div>
      </div>

      {error && (
        <div className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {error}
        </div>
      )}

      {loading && enriched.length === 0 ? (
        <div className="flex h-40 items-center justify-center text-muted-foreground">
          <Loader2 className="mr-2 size-4 animate-spin" /> 拉取 Polymarket 行情中…
        </div>
      ) : enriched.length === 0 || !hasDisplayRows ? (
        <div className="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">
          暂无符合价格区间的篮球赛事。可以去「全局参数」放宽区间或更换联赛。
        </div>
      ) : (
        (["A", "B", "C"] as PriceTier[]).map((tierId) => {
          const cfg = params.tiers.find((t) => t.id === tierId)!;
          const list = groupedGames[tierId];
          if (list.length === 0) return null;
          return (
            <section key={tierId} className="overflow-hidden rounded-xl border bg-card">
              <div className="flex items-center justify-between border-b bg-[color:var(--surface-2)] px-4 py-2">
                <div className="flex items-center gap-2">
                  <span className="rounded-md bg-primary/15 px-2 py-0.5 text-xs font-semibold text-primary">
                    区间 {tierId}
                  </span>
                  <span className="text-sm font-medium">{cfg.label}</span>
                  <span className="text-xs text-muted-foreground tabular-nums">
                    {cfg.min.toFixed(2)} – {cfg.max.toFixed(2)} · 占资金 {cfg.allocPct}%
                  </span>
                </div>
                <div className="text-xs text-muted-foreground">{list.length} 场</div>
              </div>
              {viewMode === "table" ? (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="min-w-[220px]">赛事</TableHead>
                      <TableHead className="w-[108px] whitespace-nowrap">Polymarket</TableHead>
                      <TableHead className="text-right">开盘</TableHead>
                      <TableHead className="text-right">现价</TableHead>
                      <TableHead className="text-right">价差</TableHead>
                      <TableHead className="text-right">深度</TableHead>
                      <TableHead className="text-right">24h 量</TableHead>
                      <TableHead className="text-right">建议金额</TableHead>
                      <TableHead className="text-right">止损 %</TableHead>
                      <TableHead className="text-right">操作</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {list.map((row: GameRow) => {
                      const { legs, favorite } = row;
                      const held = heldIds.has(favorite.id);
                      const spreadOk = favorite.spread <= params.maxSpread;
                      const depthOk = passesDepthCheck(favorite, params);
                      const amount = favorite.customAmount ?? favorite.suggestedAmount;
                      const stopLoss = favorite.customStopLoss ?? cfg.defaultStopLoss;
                      const topId = orderLegsForDisplay(legs)[0]?.id;
                      return (
                        <TableRow key={row.key}>
                          <TableCell>
                            <div className="font-medium leading-tight">{baseMatchTitle(favorite)}</div>
                            {favorite.chineseSubtitle ? (
                              <div className="mt-0.5 text-[11px] text-muted-foreground">
                                {favorite.chineseSubtitle}
                              </div>
                            ) : null}
                            <div className="mt-0.5 text-[11px] text-muted-foreground">
                              {favorite.league} · {formatNBATipOffET(favorite.startTime)}
                            </div>
                            <div className="mt-1 text-[10px] text-muted-foreground">
                              两侧为同一 moneyline 的两个 outcome；仅对价高一侧可下单
                            </div>
                          </TableCell>
                          <TableCell>
                            <PolymarketLink url={favorite.polymarketUrl} />
                          </TableCell>
                          <TableCell className="align-top text-muted-foreground">
                            <TwoLineMetric
                              legs={legs}
                              renderLine={(m) => (
                                <span className={m.id === topId ? "font-semibold text-foreground" : ""}>
                                  {formatPrice(m.openPrice)}
                                </span>
                              )}
                            />
                          </TableCell>
                          <TableCell className="align-top">
                            <TwoLineMetric
                              legs={legs}
                              renderLine={(m) => (
                                <span className={m.id === topId ? "font-semibold" : ""}>
                                  {formatPrice(m.midPrice)}
                                </span>
                              )}
                            />
                          </TableCell>
                          <TableCell className="align-top">
                            <TwoLineMetric
                              legs={legs}
                              renderLine={(m) => {
                                const ok = m.spread <= params.maxSpread;
                                return (
                                  <span
                                    className={cn(
                                      ok ? "text-muted-foreground" : "text-[color:var(--warning)]",
                                    )}
                                  >
                                    {(m.spread * 100).toFixed(2)}%
                                  </span>
                                );
                              }}
                            />
                          </TableCell>
                          <TableCell className="align-top">
                            <TwoLineMetric
                              legs={legs}
                              renderLine={(m) => {
                                const ok = passesDepthCheck(m, params);
                                return (
                                  <span className={cn(ok ? "text-muted-foreground" : "text-[color:var(--warning)]")}>
                                    {formatUSD(m.askDepth)}
                                  </span>
                                );
                              }}
                            />
                          </TableCell>
                          <TableCell className="align-top text-muted-foreground">
                            <TwoLineMetric
                              legs={legs}
                              renderLine={(m) => <span>{formatUSD(m.volume24h ?? 0)}</span>}
                            />
                          </TableCell>
                          <TableCell className="text-right align-middle">
                            <Input
                              type="number"
                              value={amount}
                              onChange={(e) =>
                                patchMarket(favorite.id, {
                                  customAmount: Number(e.target.value),
                                })
                              }
                              className="h-7 w-24 text-right tabular-nums"
                            />
                          </TableCell>
                          <TableCell className="text-right align-middle">
                            <Input
                              type="number"
                              value={stopLoss}
                              onChange={(e) =>
                                patchMarket(favorite.id, {
                                  customStopLoss: Number(e.target.value),
                                })
                              }
                              className="h-7 w-16 text-right tabular-nums"
                            />
                          </TableCell>
                          <TableCell className="text-right align-middle">
                            <Button
                              size="sm"
                              variant={held ? "secondary" : "default"}
                              disabled={held || !spreadOk || !depthOk || amount <= 0}
                              onClick={() => buyMarket(favorite)}
                            >
                              {held ? "已持仓" : "买入"}
                            </Button>
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
              ) : (
                <div className="grid gap-3 p-4 sm:grid-cols-1 xl:grid-cols-2">
                  {list.map((row: GameRow) => {
                    const { legs, favorite } = row;
                    const held = heldIds.has(favorite.id);
                    const spreadOk = favorite.spread <= params.maxSpread;
                    const depthOk = passesDepthCheck(favorite, params);
                    const amount = favorite.customAmount ?? favorite.suggestedAmount;
                    const stopLoss = favorite.customStopLoss ?? cfg.defaultStopLoss;
                    const topId = orderLegsForDisplay(legs)[0]?.id;
                    return (
                      <div
                        key={row.key}
                        className="flex flex-col gap-3 rounded-lg border border-border/80 bg-[color:var(--surface-2)]/40 p-4 shadow-sm"
                      >
                        <div className="flex items-start justify-between gap-3">
                          <div className="min-w-0 flex-1">
                            <div className="font-medium leading-snug">{baseMatchTitle(favorite)}</div>
                            {favorite.chineseSubtitle ? (
                              <div className="mt-0.5 text-xs text-muted-foreground">{favorite.chineseSubtitle}</div>
                            ) : null}
                            <div className="mt-1 text-xs text-muted-foreground">
                              {favorite.league} · {formatNBATipOffET(favorite.startTime)}
                            </div>
                            <div className="mt-1 text-[10px] text-muted-foreground">
                              两侧为同一 moneyline 的两个 outcome；仅对价高一侧可下单
                            </div>
                          </div>
                          <div className="shrink-0 pt-0.5">
                            <PolymarketLink url={favorite.polymarketUrl} />
                          </div>
                        </div>
                        <div className="space-y-2 text-xs">
                          <div className="text-muted-foreground">开盘</div>
                          <TwoLineMetric
                            legs={legs}
                            renderLine={(m) => (
                              <span className={m.id === topId ? "font-semibold text-foreground" : ""}>
                                {formatPrice(m.openPrice)}
                              </span>
                            )}
                          />
                          <div className="text-muted-foreground">现价</div>
                          <TwoLineMetric
                            legs={legs}
                            renderLine={(m) => (
                              <span className={m.id === topId ? "font-semibold" : ""}>
                                {formatPrice(m.midPrice)}
                              </span>
                            )}
                          />
                          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                            <div>
                              <div className="text-muted-foreground">价差</div>
                              <TwoLineMetric
                                legs={legs}
                                renderLine={(m) => {
                                  const ok = m.spread <= params.maxSpread;
                                  return (
                                    <span
                                      className={cn(
                                        "font-medium",
                                        ok ? "text-muted-foreground" : "text-[color:var(--warning)]",
                                      )}
                                    >
                                      {(m.spread * 100).toFixed(2)}%
                                    </span>
                                  );
                                }}
                              />
                            </div>
                            <div>
                              <div className="text-muted-foreground">深度</div>
                              <TwoLineMetric
                                legs={legs}
                                renderLine={(m) => {
                                  const ok = passesDepthCheck(m, params);
                                  return (
                                    <span
                                      className={cn(
                                        "font-medium",
                                        ok ? "text-muted-foreground" : "text-[color:var(--warning)]",
                                      )}
                                    >
                                      {formatUSD(m.askDepth)}
                                    </span>
                                  );
                                }}
                              />
                            </div>
                            <div className="col-span-2 sm:col-span-2">
                              <div className="text-muted-foreground">24h 量</div>
                              <TwoLineMetric legs={legs} renderLine={(m) => <span>{formatUSD(m.volume24h ?? 0)}</span>} />
                            </div>
                          </div>
                        </div>
                        <div className="flex flex-wrap items-end justify-between gap-3 border-t border-border/60 pt-3">
                          <div className="flex flex-wrap items-end gap-3">
                            <div className="space-y-1">
                              <div className="text-[11px] text-muted-foreground">建议金额（热门侧）</div>
                              <Input
                                type="number"
                                value={amount}
                                onChange={(e) =>
                                  patchMarket(favorite.id, {
                                    customAmount: Number(e.target.value),
                                  })
                                }
                                className="h-8 w-28 text-right tabular-nums"
                              />
                            </div>
                            <div className="space-y-1">
                              <div className="text-[11px] text-muted-foreground">止损 %</div>
                              <Input
                                type="number"
                                value={stopLoss}
                                onChange={(e) =>
                                  patchMarket(favorite.id, {
                                    customStopLoss: Number(e.target.value),
                                  })
                                }
                                className="h-8 w-20 text-right tabular-nums"
                              />
                            </div>
                          </div>
                          <Button
                            size="sm"
                            className="min-w-[72px]"
                            variant={held ? "secondary" : "default"}
                            disabled={held || !spreadOk || !depthOk || amount <= 0}
                            onClick={() => buyMarket(favorite)}
                          >
                            {held ? "已持仓" : "买入"}
                          </Button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </section>
          );
        })
      )}

      <div className="sticky bottom-0 -mx-4 border-t bg-background/95 px-4 py-3 backdrop-blur">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3">
          <div className="text-sm">
            <span className="text-muted-foreground">总拟投入：</span>
            <span className="font-semibold tabular-nums">{formatUSD(totalPlanned)}</span>
            <span className="ml-4 text-muted-foreground">可用：</span>
            <span className="font-semibold tabular-nums">{formatUSD(wallet.usdcBalance)}</span>
          </div>
          <div className="flex gap-2">
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button size="sm" disabled={!hasDisplayRows}>
                  <ShoppingCart className="size-4" /> 一键批量买入
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>确认批量买入？</AlertDialogTitle>
                  <AlertDialogDescription>
                    将按当前建议金额买入所有通过深度 / 价差校验的赛事，共计{" "}
                    {formatUSD(totalPlanned)}。
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>取消</AlertDialogCancel>
                  <AlertDialogAction onClick={buyAll}>确认买入</AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>

            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button size="sm" variant="destructive">
                  <XCircle className="size-4" /> 一键全平
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>确认全部平仓？</AlertDialogTitle>
                  <AlertDialogDescription>
                    将按当前市价卖出全部持仓。此操作无法撤销。
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>取消</AlertDialogCancel>
                  <AlertDialogAction
                    onClick={() => usePositionsStore.getState().closeAll()}
                  >
                    全部卖出
                  </AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </div>
        </div>
      </div>
    </div>
  );
}