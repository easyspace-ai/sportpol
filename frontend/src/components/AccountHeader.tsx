import { Link, useNavigate } from "@tanstack/react-router";
import { LogOut, Wallet } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ThemeToggle } from "./ThemeToggle";
import { useWalletStore, useParamsStore } from "@/lib/store";
import { formatUSD } from "@/lib/calc";

function shortAddr(a: string) {
  return `${a.slice(0, 6)}…${a.slice(-4)}`;
}

export function AccountHeader() {
  const wallet = useWalletStore();
  const params = useParamsStore((s) => s.params);
  const navigate = useNavigate();

  const dailyPool = wallet.usdcBalance * (params.dailyBudgetPct / 100);

  const handleLogout = () => {
    wallet.disconnect();
    navigate({ to: "/login" });
  };

  return (
    <header className="sticky top-0 z-40 border-b bg-background/80 backdrop-blur supports-[backdrop-filter]:bg-background/60">
      <div className="mx-auto flex h-14 max-w-7xl items-center justify-between gap-4 px-4">
        <Link to="/" className="flex items-center gap-2">
          <div className="flex size-8 items-center justify-center rounded-lg bg-primary/15 text-primary">
            <Wallet className="size-4" />
          </div>
          <div className="leading-tight">
            <div className="text-sm font-semibold">PolyHoops</div>
            <div className="text-[10px] uppercase tracking-wider text-muted-foreground">
              篮球交易终端
            </div>
          </div>
        </Link>

        <div className="flex items-center gap-3">
          <div className="hidden items-center gap-4 rounded-lg border bg-card px-3 py-1.5 text-xs sm:flex">
            <div>
              <div className="text-muted-foreground">USDC</div>
              <div className="font-semibold tabular-nums">{formatUSD(wallet.usdcBalance)}</div>
            </div>
            <div className="h-6 w-px bg-border" />
            <div>
              <div className="text-muted-foreground">今日资金池</div>
              <div className="font-semibold tabular-nums text-primary">{formatUSD(dailyPool)}</div>
            </div>
            <div className="h-6 w-px bg-border" />
            <div>
              <div className="text-muted-foreground">钱包</div>
              <div className="font-mono text-[11px]">
                {wallet.address ? shortAddr(wallet.address) : "未连接"}
              </div>
            </div>
          </div>

          <ThemeToggle />
          {wallet.address && (
            <Button variant="ghost" size="icon" onClick={handleLogout} aria-label="退出">
              <LogOut className="size-4" />
            </Button>
          )}
        </div>
      </div>
    </header>
  );
}