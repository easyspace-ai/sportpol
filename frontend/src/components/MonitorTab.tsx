import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { StatCard } from "./StatCard";
import { useMarketStore } from "@/lib/store";
import { formatPct, formatPrice, formatUSD } from "@/lib/calc";
import { cn } from "@/lib/utils";
import {
  fetchMonitorSnapshot,
  fetchPositions,
  wsMonitorURL,
  type BackendPaperPosition,
  type MonitorSnapshot,
  type MonitorSnapshotPositionRow,
} from "@/lib/polymarket";
import {
  closeBackendPosition,
  fetchCLOBOrders,
  fetchCLOBTrades,
  marketSell,
  type CLOBTradeRow,
  type PlaceOrderResult,
} from "@/lib/tradingApi";

function fmtCents(p: number): string {
  if (!(p > 0)) return "—";
  return `${Math.round(p * 100)}¢`;
}

function rowTitle(
  row: MonitorSnapshotPositionRow,
  questionByMarketId: Map<string, string>,
): string {
  return questionByMarketId.get(row.marketId) ?? `Market ${row.marketId}`;
}

type SubTab = "positions" | "orders" | "history";

/** 以 GET /positions 为准合并快照行情；避免仅依赖 /monitor/snapshot 或 WS 缺字段时列表为空。 */
function mergeDisplayRows(
  backend: BackendPaperPosition[],
  snap: MonitorSnapshot | null,
): MonitorSnapshotPositionRow[] {
  const live = backend.filter(
    (p) => !p.paper && (p.state === "open" || p.state === "stopped_out"),
  );
  const snapRows = snap?.positions ?? [];
  return live.map((p) => {
    const sr = snapRows.find((r) => r.id === p.id);
    if (sr) return sr;
    const mid = p.avgEntryPrice > 0 ? p.avgEntryPrice : 0;
    const unreal = p.shares > 0 && mid > 0 ? p.shares * mid - p.costUsdc : 0;
    return {
      id: p.id,
      marketId: p.marketId,
      eventId: p.eventId,
      tokenId: p.tokenId,
      shares: p.shares,
      costUsdc: p.costUsdc,
      stopTrailPct: p.stopTrailPct,
      outcomeLabel: p.outcomeLabel,
      state: p.state,
      monitoringActive: p.monitoringActive,
      highWaterMark: p.highWaterMark,
      bid: 0,
      ask: 0,
      mid,
      unrealizedMidUsdc: unreal,
      paper: !!p.paper,
    };
  });
}

export function MonitorTab() {
  const markets = useMarketStore((s) => s.markets);
  const questionByMarketId = useMemo(() => {
    const m = new Map<string, string>();
    for (const mk of markets) {
      m.set(mk.id, mk.question);
    }
    return m;
  }, [markets]);

  const [subTab, setSubTab] = useState<SubTab>("positions");

  const [snapshot, setSnapshot] = useState<MonitorSnapshot | null>(null);
  const [snapError, setSnapError] = useState<string | null>(null);
  const [backendPositions, setBackendPositions] = useState<BackendPaperPosition[]>([]);
  const [positionsErr, setPositionsErr] = useState<string | null>(null);
  const [dataReady, setDataReady] = useState(false);

  const [orders, setOrders] = useState<PlaceOrderResult[]>([]);
  const [ordersErr, setOrdersErr] = useState<string | null>(null);
  const [trades, setTrades] = useState<CLOBTradeRow[]>([]);
  const [tradesErr, setTradesErr] = useState<string | null>(null);

  const normalizeSnapshot = useCallback((raw: MonitorSnapshot): MonitorSnapshot => ({
    ...raw,
    positions: Array.isArray(raw.positions) ? raw.positions : [],
  }), []);

  const refreshAll = useCallback(async () => {
    const [snapRes, posRes] = await Promise.allSettled([
      fetchMonitorSnapshot(),
      fetchPositions(false),
    ]);
    if (snapRes.status === "fulfilled") {
      setSnapshot(normalizeSnapshot(snapRes.value));
      setSnapError(null);
    } else {
      setSnapError((snapRes.reason as Error).message);
    }
    if (posRes.status === "fulfilled") {
      setBackendPositions(posRes.value);
      setPositionsErr(null);
    } else {
      setPositionsErr((posRes.reason as Error).message);
      setBackendPositions([]);
    }
    setDataReady(true);
  }, [normalizeSnapshot]);

  useEffect(() => {
    void refreshAll();
    const t = window.setInterval(() => void refreshAll(), 10_000);
    return () => window.clearInterval(t);
  }, [refreshAll]);

  useEffect(() => {
    const url = wsMonitorURL();
    let ws: WebSocket | null = null;
    try {
      ws = new WebSocket(url);
      ws.onmessage = (ev) => {
        try {
          const s = JSON.parse(ev.data as string) as MonitorSnapshot;
          if (s && typeof s.totalCostUsdc === "number") {
            setSnapshot(normalizeSnapshot(s));
            setSnapError(null);
          }
        } catch {
          /* ignore */
        }
      };
    } catch {
      /* no ws */
    }
    return () => {
      if (ws && ws.readyState === WebSocket.OPEN) ws.close();
    };
  }, [normalizeSnapshot]);

  useEffect(() => {
    if (subTab !== "orders") return;
    void (async () => {
      try {
        const r = await fetchCLOBOrders(80);
        setOrders(Array.isArray(r.data) ? r.data : []);
        setOrdersErr(null);
      } catch (e) {
        setOrdersErr((e as Error).message);
        setOrders([]);
      }
    })();
  }, [subTab]);

  useEffect(() => {
    if (subTab !== "history") return;
    void (async () => {
      try {
        const r = await fetchCLOBTrades(80);
        setTrades(Array.isArray(r.data) ? r.data : []);
        setTradesErr(null);
      } catch (e) {
        setTradesErr((e as Error).message);
        setTrades([]);
      }
    })();
  }, [subTab]);

  const liveRows = useMemo(
    () => mergeDisplayRows(backendPositions, snapshot),
    [backendPositions, snapshot],
  );

  const stoppedCount = useMemo(
    () => backendPositions.filter((p) => !p.paper && p.state === "stopped_out").length,
    [backendPositions],
  );

  const totalInvest = useMemo(() => {
    if (snapshot && snapshot.totalCostUsdc > 0) return snapshot.totalCostUsdc;
    return backendPositions
      .filter((p) => !p.paper && p.state === "open")
      .reduce((s, p) => s + p.costUsdc, 0);
  }, [snapshot, backendPositions]);

  const totalPnl = useMemo(() => {
    if (snapshot != null) return snapshot.unrealizedMidUsdc;
    return liveRows.reduce((s, r) => s + (r.unrealizedMidUsdc ?? 0), 0);
  }, [snapshot, liveRows]);

  const tpProgress = snapshot?.globalTpProgressPct ?? 0;
  const globalTpPctDisplay =
    snapshot?.risk.globalTakeProfitPct != null
      ? snapshot.risk.globalTakeProfitPct <= 1
        ? snapshot.risk.globalTakeProfitPct * 100
        : snapshot.risk.globalTakeProfitPct
      : 15;

  const openOrderRows = useMemo(() => {
    return orders.filter((o) => {
      const st = String(o.status ?? "").toUpperCase();
      return st === "LIVE" || st === "OPEN";
    });
  }, [orders]);

  const [sellingId, setSellingId] = useState<string | null>(null);

  const sellRow = async (row: MonitorSnapshotPositionRow) => {
    if (!row.tokenId || row.shares <= 0) return;
    setSellingId(row.id);
    try {
      await marketSell({ tokenId: row.tokenId, shares: row.shares });
      await closeBackendPosition(row.id);
      await refreshAll();
    } catch (e) {
      setSnapError((e as Error).message);
    } finally {
      setSellingId(null);
    }
  };

  return (
    <div className="space-y-6">
      {snapError ? (
        <div className="rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          快照: {snapError}
        </div>
      ) : null}
      {positionsErr ? (
        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-900 dark:text-amber-100">
          持仓 API: {positionsErr}（请确认 VITE_BACKEND_BASE_URL 指向正在运行的后端）
        </div>
      ) : null}

      <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
        <StatCard label="持仓总投入" value={formatUSD(totalInvest)} />
        <StatCard
          label="当前总浮盈"
          value={formatUSD(totalPnl)}
          tone={totalPnl >= 0 ? "profit" : "loss"}
          hint={totalInvest > 0 ? formatPct((totalPnl / totalInvest) * 100) : "—"}
        />
        <StatCard label="已止损场次" value={String(stoppedCount)} tone="warning" />
        <div className="rounded-xl border bg-card p-4 shadow-sm">
          <div className="text-xs uppercase tracking-wider text-muted-foreground">
            全局止盈进度
          </div>
          <div className="mt-2 text-2xl font-semibold tabular-nums">
            {tpProgress.toFixed(0)}%
          </div>
          <Progress value={Math.min(100, Math.max(0, tpProgress))} className="mt-2 h-1.5" />
          <div className="mt-1 text-[11px] text-muted-foreground">
            目标 +{globalTpPctDisplay.toFixed(0)}%
          </div>
        </div>
      </div>

      <Tabs value={subTab} onValueChange={(v) => setSubTab(v as SubTab)} className="w-full">
        <TabsList className="grid w-full max-w-lg grid-cols-3">
          <TabsTrigger value="positions">持仓</TabsTrigger>
          <TabsTrigger value="orders">未成交订单</TabsTrigger>
          <TabsTrigger value="history">历史记录</TabsTrigger>
        </TabsList>

        <TabsContent value="positions" className="mt-4">
          <div className="overflow-hidden rounded-xl border bg-card">
            <div className="border-b px-4 py-2 text-sm font-medium">实时持仓</div>
            <div className="overflow-x-auto">
              {!dataReady ? (
                <div className="p-8 text-center text-sm text-muted-foreground">加载中…</div>
              ) : liveRows.length === 0 ? (
                <div className="p-8 text-center text-sm text-muted-foreground">
                  暂无持仓，去「赛事交易」下单。若已下单仍为空，请确认浏览器访问的后端与下单为同一地址。
                </div>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="min-w-[220px] whitespace-nowrap">盘口</TableHead>
                      <TableHead className="whitespace-nowrap text-right">均价 → 现价</TableHead>
                      <TableHead className="whitespace-nowrap text-right">交易金额</TableHead>
                      <TableHead className="whitespace-nowrap text-right">可赢利金额</TableHead>
                      <TableHead className="whitespace-nowrap text-right">价值</TableHead>
                      <TableHead className="whitespace-nowrap text-right">高水位</TableHead>
                      <TableHead className="whitespace-nowrap text-right">止损</TableHead>
                      <TableHead className="whitespace-nowrap text-right">状态</TableHead>
                      <TableHead className="whitespace-nowrap text-right">操作</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {liveRows.map((p) => {
                      const mid = p.mid ?? 0;
                      const entryPx = p.shares > 0 ? p.costUsdc / p.shares : 0;
                      const markValue = p.shares > 0 && mid > 0 ? p.shares * mid : 0;
                      const potentialWin = p.shares > 0 ? p.shares * 1 : 0;
                      const trailPct =
                        p.stopTrailPct > 0
                          ? p.stopTrailPct <= 1
                            ? p.stopTrailPct * 100
                            : p.stopTrailPct
                          : 20;
                      const title = rowTitle(p, questionByMarketId);
                      const lbl = (p.outcomeLabel || "").trim();
                      return (
                        <TableRow key={p.id}>
                          <TableCell>
                            <div className="flex items-start gap-2">
                              <div className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-muted text-xs font-medium text-muted-foreground">
                                🏀
                              </div>
                              <div className="min-w-0">
                                <div className="font-medium leading-tight">{title}</div>
                                <div className="mt-1 flex flex-wrap items-center gap-2">
                                  {lbl ? (
                                    <Badge
                                      variant="secondary"
                                      className="rounded-md bg-amber-500/15 px-2 py-0 text-[11px] font-medium text-amber-900 dark:text-amber-100"
                                    >
                                      {lbl} {fmtCents(entryPx)}
                                    </Badge>
                                  ) : (
                                    <Badge
                                      variant="secondary"
                                      className="rounded-md px-2 py-0 text-[11px]"
                                    >
                                      {fmtCents(entryPx)}
                                    </Badge>
                                  )}
                                  <span className="text-[11px] text-muted-foreground">
                                    {p.shares >= 10
                                      ? `${p.shares.toFixed(1)} 份额`
                                      : `${p.shares.toFixed(2)} 份额`}
                                  </span>
                                  <span className="text-[11px] text-muted-foreground">
                                    {p.monitoringActive ? "监控中" : "未武装"}
                                  </span>
                                </div>
                              </div>
                            </div>
                          </TableCell>
                          <TableCell className="text-right tabular-nums text-sm">
                            {fmtCents(entryPx)} → {fmtCents(mid)}
                          </TableCell>
                          <TableCell className="text-right tabular-nums">
                            {formatUSD(p.costUsdc)}
                          </TableCell>
                          <TableCell className="text-right tabular-nums text-muted-foreground">
                            {formatUSD(potentialWin)}
                          </TableCell>
                          <TableCell className="text-right">
                            <div className="font-semibold tabular-nums">{formatUSD(markValue)}</div>
                            <div
                              className={cn(
                                "text-[11px] tabular-nums",
                                p.unrealizedMidUsdc >= 0
                                  ? "text-[color:var(--profit)]"
                                  : "text-[color:var(--loss)]",
                              )}
                            >
                              {formatUSD(p.unrealizedMidUsdc)}{" "}
                              {entryPx > 0
                                ? formatPct(((mid - entryPx) / entryPx) * 100)
                                : ""}
                            </div>
                          </TableCell>
                          <TableCell className="text-right tabular-nums text-muted-foreground">
                            {formatPrice(p.highWaterMark)}
                          </TableCell>
                          <TableCell className="text-right tabular-nums">{trailPct.toFixed(0)}%</TableCell>
                          <TableCell className="text-right">
                            <span
                              className={cn(
                                "rounded-md px-2 py-0.5 text-[11px] font-medium",
                                p.state === "stopped_out"
                                  ? "bg-[color:var(--loss)]/15 text-[color:var(--loss)]"
                                  : "bg-[color:var(--profit)]/15 text-[color:var(--profit)]",
                              )}
                            >
                              {p.state === "stopped_out" ? "已止损" : "持有中"}
                            </span>
                          </TableCell>
                          <TableCell className="text-right">
                            <Button
                              size="sm"
                              variant="outline"
                              disabled={sellingId === p.id || p.state !== "open"}
                              onClick={() => void sellRow(p)}
                            >
                              {sellingId === p.id ? "…" : "卖出"}
                            </Button>
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
              )}
            </div>
          </div>
        </TabsContent>

        <TabsContent value="orders" className="mt-4">
          <div className="overflow-hidden rounded-xl border bg-card">
            <div className="border-b px-4 py-2 text-sm font-medium">未成交订单（CLOB LIVE / OPEN）</div>
            {ordersErr ? (
              <div className="p-6 text-sm text-destructive">{ordersErr}</div>
            ) : openOrderRows.length === 0 ? (
              <div className="p-8 text-center text-sm text-muted-foreground">
                暂无未成交挂单，或尚未拉取到数据。
              </div>
            ) : (
              <div className="overflow-x-auto">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>订单</TableHead>
                      <TableHead className="text-right">价格</TableHead>
                      <TableHead className="text-right">数量</TableHead>
                      <TableHead className="text-right">已成交</TableHead>
                      <TableHead className="text-right">状态</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {openOrderRows.map((o, i) => (
                      <TableRow key={(o.orderID || o.id || String(i)) as string}>
                        <TableCell className="max-w-[280px] truncate font-mono text-xs">
                          {(o.orderID || o.id) as string}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">{o.price ?? "—"}</TableCell>
                        <TableCell className="text-right tabular-nums">
                          {o.original_size ?? "—"}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">
                          {o.size_matched ?? "—"}
                        </TableCell>
                        <TableCell className="text-right text-sm">{o.status ?? "—"}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </div>
        </TabsContent>

        <TabsContent value="history" className="mt-4">
          <div className="overflow-hidden rounded-xl border bg-card">
            <div className="border-b px-4 py-2 text-sm font-medium">历史成交（CLOB）</div>
            {tradesErr ? (
              <div className="p-6 text-sm text-destructive">{tradesErr}</div>
            ) : trades.length === 0 ? (
              <div className="p-8 text-center text-sm text-muted-foreground">
                暂无成交记录。
              </div>
            ) : (
              <div className="overflow-x-auto">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>成交</TableHead>
                      <TableHead className="text-right">方向</TableHead>
                      <TableHead className="text-right">价格</TableHead>
                      <TableHead className="text-right">数量</TableHead>
                      <TableHead className="text-right">时间</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {trades.map((t, i) => (
                      <TableRow key={t.id || String(i)}>
                        <TableCell className="max-w-[200px] truncate font-mono text-xs">
                          {t.id ?? "—"}
                        </TableCell>
                        <TableCell className="text-right text-sm">{t.side ?? "—"}</TableCell>
                        <TableCell className="text-right tabular-nums">{t.price ?? "—"}</TableCell>
                        <TableCell className="text-right tabular-nums">{t.size ?? "—"}</TableCell>
                        <TableCell className="text-right text-xs text-muted-foreground">
                          {t.timestamp
                            ? new Date(t.timestamp * 1000).toLocaleString()
                            : t.match_time ?? "—"}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </div>
        </TabsContent>
      </Tabs>
    </div>
  );
}
