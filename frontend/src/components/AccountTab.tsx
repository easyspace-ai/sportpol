import { useNavigate } from "@tanstack/react-router";
import { Button } from "@/components/ui/button";
import { useWalletStore, useParamsStore } from "@/lib/store";
import { formatUSD } from "@/lib/calc";

export function AccountTab() {
  const wallet = useWalletStore();
  const params = useParamsStore((s) => s.params);
  const navigate = useNavigate();

  const dailyPool = wallet.usdcBalance * (params.dailyBudgetPct / 100);

  return (
    <div className="grid gap-4 md:grid-cols-2">
      <div className="rounded-xl border bg-card p-5">
        <div className="text-xs uppercase tracking-wider text-muted-foreground">钱包地址</div>
        <div className="mt-2 break-all font-mono text-sm">
          {wallet.address ?? "未连接"}
        </div>
        <div className="mt-4 flex gap-2">
          {wallet.address ? (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                wallet.disconnect();
                navigate({ to: "/login" });
              }}
            >
              断开连接
            </Button>
          ) : (
            <Button size="sm" onClick={() => navigate({ to: "/login" })}>
              导入私钥
            </Button>
          )}
        </div>
      </div>

      <div className="rounded-xl border bg-card p-5">
        <div className="text-xs uppercase tracking-wider text-muted-foreground">USDC 余额</div>
        <div className="mt-2 text-3xl font-semibold tabular-nums">
          {formatUSD(wallet.usdcBalance)}
        </div>
        <div className="mt-1 text-xs text-muted-foreground">
          今日可用资金池 {formatUSD(dailyPool)}（{params.dailyBudgetPct}%）
        </div>
        <div className="mt-3 text-[11px] text-muted-foreground">
          注：当前余额为 Mock 值，实际链上余额需接入 Polygon RPC 后读取。
        </div>
      </div>

      <div className="rounded-xl border bg-card p-5 md:col-span-2">
        <div className="text-xs uppercase tracking-wider text-muted-foreground">安全提示</div>
        <ul className="mt-2 space-y-1 text-sm text-muted-foreground">
          <li>• 私钥只保存在浏览器内存中，刷新页面即清除。</li>
          <li>• 第一版前端不会发起任何链上交易，所有买卖均为本地状态变更。</li>
          <li>• 行情来自 Polymarket 公开 gamma-api，仅作只读展示。</li>
        </ul>
      </div>
    </div>
  );
}