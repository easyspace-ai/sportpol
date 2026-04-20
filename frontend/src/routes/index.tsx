import { useEffect } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AccountHeader } from "@/components/AccountHeader";
import { MarketsTab } from "@/components/MarketsTab";
import { MonitorTab } from "@/components/MonitorTab";
import { SettingsTab } from "@/components/SettingsTab";
import { AccountTab } from "@/components/AccountTab";
import { useWalletStore } from "@/lib/store";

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
  const navigate = useNavigate();
  const address = useWalletStore((s) => s.address);

  useEffect(() => {
    if (!address) navigate({ to: "/login" });
  }, [address, navigate]);

  return (
    <div className="min-h-screen bg-background text-foreground">
      <AccountHeader />
      <main className="mx-auto max-w-7xl px-4 py-6">
        <Tabs defaultValue="markets" className="w-full">
          <TabsList className="grid w-full grid-cols-4 md:w-auto md:inline-grid">
            <TabsTrigger value="markets">赛事交易</TabsTrigger>
            <TabsTrigger value="monitor">实时监控</TabsTrigger>
            <TabsTrigger value="settings">全局参数</TabsTrigger>
            <TabsTrigger value="account">账户</TabsTrigger>
          </TabsList>

          <TabsContent value="markets" className="mt-6">
            <MarketsTab />
          </TabsContent>
          <TabsContent value="monitor" className="mt-6">
            <MonitorTab />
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
