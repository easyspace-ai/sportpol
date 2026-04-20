import { useEffect } from "react";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { StatCard } from "./StatCard";
import { useMarketStore, useParamsStore, usePositionsStore } from "@/lib/store";
import { formatPct, formatPrice, formatUSD } from "@/lib/calc";
import { cn } from "@/lib/utils";

export function MonitorTab() {
  const params = useParamsStore((s) => s.params);
  const { markets } = useMarketStore();
  const { positions, patch, closeOne } = usePositionsStore();

  // 同步实时价格 + 高水位 + 止损触发
  useEffect(() => {
    for (const p of positions) {
      if (p.status !== "bought") continue;
      const m = markets.find((mk) => mk.id === p.marketId);
      if (!m) continue;
      const price = m.midPrice;
      const hwm = Math.max(p.highWaterMark, price);
      const pnl = (price - p.entryPrice) * p.shares;
      const pnlPct = ((price - p.entryPrice) / p.entryPrice) * 100;
      const drawdown = ((hwm - price) / hwm) * 100;
      const triggered = drawdown >= p.stopLossPct;
      patch(p.marketId, {
        currentPrice: price,
        highWaterMark: hwm,
        pnl,
        pnlPct,
        status: triggered ? "stopped" : "bought",
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [markets]);

  const active = positions.filter((p) => p.status === "bought" || p.status === "stopped");
  const totalInvest = active.reduce((s, p) => s + p.amountUSDC, 0);
  const totalPnl = active.reduce((s, p) => s + p.pnl, 0);
  const stoppedCount = positions.filter((p) => p.status === "stopped").length;
  const tpProgress =
    totalInvest > 0
      ? Math.min(100, ((totalPnl / totalInvest) * 100 * 100) / params.globalTakeProfitPct)
      : 0;

  return (
    <div className="space-y-6">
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
          <Progress value={tpProgress} className="mt-2 h-1.5" />
          <div className="mt-1 text-[11px] text-muted-foreground">
            目标 +{params.globalTakeProfitPct}%
          </div>
        </div>
      </div>

      <div className="overflow-hidden rounded-xl border bg-card">
        <div className="border-b px-4 py-2 text-sm font-medium">实时持仓</div>
        {active.length === 0 ? (
          <div className="p-8 text-center text-sm text-muted-foreground">
            暂无持仓，去「赛事交易」下单。
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="min-w-[260px]">持仓</TableHead>
                <TableHead className="text-right">入场价</TableHead>
                <TableHead className="text-right">现价</TableHead>
                <TableHead className="text-right">高水位</TableHead>
                <TableHead className="text-right">浮盈</TableHead>
                <TableHead className="text-right">止损</TableHead>
                <TableHead className="text-right">状态</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {active.map((p) => (
                <TableRow key={p.marketId}>
                  <TableCell>
                    <div className="font-medium leading-tight">{p.question}</div>
                    <div className="text-[11px] text-muted-foreground">
                      {p.league} · 区间 {p.tier} · {formatUSD(p.amountUSDC)}
                    </div>
                  </TableCell>
                  <TableCell className="text-right tabular-nums">
                    {formatPrice(p.entryPrice)}
                  </TableCell>
                  <TableCell className="text-right font-semibold tabular-nums">
                    {formatPrice(p.currentPrice)}
                  </TableCell>
                  <TableCell className="text-right tabular-nums text-muted-foreground">
                    {formatPrice(p.highWaterMark)}
                  </TableCell>
                  <TableCell
                    className={cn(
                      "text-right font-semibold tabular-nums",
                      p.pnl >= 0 ? "text-[color:var(--profit)]" : "text-[color:var(--loss)]",
                    )}
                  >
                    {formatUSD(p.pnl)}
                    <div className="text-[11px] font-normal">{formatPct(p.pnlPct)}</div>
                  </TableCell>
                  <TableCell className="text-right tabular-nums">{p.stopLossPct}%</TableCell>
                  <TableCell className="text-right">
                    <span
                      className={cn(
                        "rounded-md px-2 py-0.5 text-[11px] font-medium",
                        p.status === "stopped"
                          ? "bg-[color:var(--loss)]/15 text-[color:var(--loss)]"
                          : "bg-[color:var(--profit)]/15 text-[color:var(--profit)]",
                      )}
                    >
                      {p.status === "stopped" ? "已止损" : "持有中"}
                    </span>
                  </TableCell>
                  <TableCell className="text-right">
                    <Button size="sm" variant="outline" onClick={() => closeOne(p.marketId)}>
                      卖出
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </div>
    </div>
  );
}