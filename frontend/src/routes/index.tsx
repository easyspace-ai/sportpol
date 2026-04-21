import { createFileRoute } from "@tanstack/react-router";
import { useEffect } from "react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AccountHeader } from "@/components/AccountHeader";
import { MarketsTab } from "@/components/MarketsTab";
import { MonitorTab } from "@/components/MonitorTab";
import { SettingsTab } from "@/components/SettingsTab";
import { AccountTab } from "@/components/AccountTab";
import { PaperTestTab } from "@/components/PaperTestTab";
import { fetchPositions, startMonitorFeed } from "@/lib/polymarket";
import { backendRowToPosition } from "@/lib/positionsSync";
import { patchRiskConfig } from "@/lib/tradingApi";
import { useMarketStore, useParamsStore, usePositionsStore } from "@/lib/store";

export const Route = createFileRoute("/")({
  component: Dashboard,
  head: () => ({
    meta: [
      { title: "PolyHoops · Polymarket 篮球交易终端" },
      {
        name: "description",
        content: "为 Polymarket 篮球赛事打造的自动化交易工作台：行情、风控、批量下单一站式。",
      },
    ],
  }),
});

function Dashboard() {
  const params = useParamsStore((s) => s.params);
  const markets = useMarketStore((s) => s.markets);

  /** Sync UI 全局参数 → 后端风控（小数）。 */
  useEffect(() => {
    const pct = (n: number) => (n > 1 ? n / 100 : n);
    void patchRiskConfig({
      globalTakeProfitPct: pct(params.globalTakeProfitPct),
      defaultStopTrailPct: pct(params.defaultStopLossPct),
    }).catch(() => {});
  }, [params.globalTakeProfitPct, params.defaultStopLossPct]);

  /** 刷新后从后端恢复实盘持仓 + 尝试启动行情订阅。 */
  useEffect(() => {
    void (async () => {
      try {
        const rows = await fetchPositions(false);
        const p = useParamsStore.getState().params;
        const mk = useMarketStore.getState().markets;
        const mapped = rows
          .filter((r) => !r.paper)
          .map((r) => backendRowToPosition(r, mk, p));
        usePositionsStore.getState().replaceFromBackend(mapped);
        try {
          await startMonitorFeed();
        } catch {
          /* 无仓位或订阅失败 */
        }
      } catch {
        /* 后端不可用 */
      }
    })();
  }, []);

  /** 行情列表首次有数据后，用市场标题再合并一次持仓展示。 */
  useEffect(() => {
    if (markets.length === 0) return;
    void (async () => {
      try {
        const rows = await fetchPositions(false);
        const p = useParamsStore.getState().params;
        const mapped = rows
          .filter((r) => !r.paper)
          .map((r) => backendRowToPosition(r, markets, p));
        usePositionsStore.getState().replaceFromBackend(mapped);
      } catch {
        /* ignore */
      }
    })();
  }, [markets.length]);

  return (
    <div className="min-h-screen bg-background text-foreground">
      <AccountHeader />
      <main className="mx-auto max-w-7xl px-4 py-6">
        <Tabs defaultValue="markets" className="w-full">
          <TabsList className="grid w-full grid-cols-2 gap-1 sm:grid-cols-3 md:w-auto md:inline-grid md:grid-cols-5">
            <TabsTrigger value="markets">赛事交易</TabsTrigger>
            <TabsTrigger value="monitor">实时监控</TabsTrigger>
            <TabsTrigger value="paper">测试</TabsTrigger>
            <TabsTrigger value="settings">全局参数</TabsTrigger>
            <TabsTrigger value="account">账户</TabsTrigger>
          </TabsList>

          <TabsContent value="markets" className="mt-6">
            <MarketsTab />
          </TabsContent>
          <TabsContent value="monitor" className="mt-6">
            <MonitorTab />
          </TabsContent>
          <TabsContent value="paper" className="mt-6">
            <PaperTestTab />
          </TabsContent>
          <TabsContent value="settings" className="mt-6">
            <SettingsTab />
          </TabsContent>
          <TabsContent value="account" className="mt-6">
            <AccountTab />
          </TabsContent>
        </Tabs>
      </main>
    </div>
  );
}
