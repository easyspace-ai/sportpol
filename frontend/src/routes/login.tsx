import { useState } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Wallet as WalletIcon, KeyRound, Loader2 } from "lucide-react";
import { Wallet } from "ethers";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ThemeToggle } from "@/components/ThemeToggle";
import { useWalletStore } from "@/lib/store";

export const Route = createFileRoute("/login")({
  component: LoginPage,
  head: () => ({
    meta: [
      { title: "导入私钥 · PolyHoops" },
      { name: "description", content: "导入 EVM 私钥进入篮球交易工作台。私钥仅本地解析。" },
    ],
  }),
});

function LoginPage() {
  const navigate = useNavigate();
  const setWallet = useWalletStore((s) => s.setWallet);
  const [pk, setPk] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const trimmed = pk.trim();
      const normalized = trimmed.startsWith("0x") ? trimmed : `0x${trimmed}`;
      const w = new Wallet(normalized);
      setWallet({ address: w.address, privateKey: normalized });
      navigate({ to: "/" });
    } catch {
      setError("无效的私钥，请检查格式（64 位 hex，可带 0x 前缀）。");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4">
      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>
      <div className="w-full max-w-md rounded-2xl border bg-card p-8 shadow-lg">
        <div className="mb-6 flex items-center gap-3">
          <div className="flex size-10 items-center justify-center rounded-xl bg-primary/15 text-primary">
            <WalletIcon className="size-5" />
          </div>
          <div>
            <h1 className="text-lg font-semibold">PolyHoops</h1>
            <p className="text-xs text-muted-foreground">Polymarket 篮球交易终端</p>
          </div>
        </div>

        <form onSubmit={submit} className="space-y-4">
          <div>
            <Label htmlFor="pk" className="text-sm">
              EVM 私钥
            </Label>
            <div className="relative mt-1.5">
              <KeyRound className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                id="pk"
                type="password"
                placeholder="0x..."
                value={pk}
                onChange={(e) => setPk(e.target.value)}
                className="pl-9 font-mono text-xs"
                autoComplete="off"
              />
            </div>
            <p className="mt-1.5 text-[11px] text-muted-foreground">
              私钥仅在浏览器内存中解析地址，不会上传或持久化，刷新即清除。
            </p>
          </div>

          {error && (
            <div className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {error}
            </div>
          )}

          <Button type="submit" className="w-full" disabled={!pk || busy}>
            {busy && <Loader2 className="size-4 animate-spin" />}
            进入工作台
          </Button>

          <Button
            type="button"
            variant="ghost"
            className="w-full text-xs"
            onClick={() => {
              const w = Wallet.createRandom();
              setPk(w.privateKey);
            }}
          >
            生成测试私钥（仅演示）
          </Button>
        </form>
      </div>
    </div>
  );
}