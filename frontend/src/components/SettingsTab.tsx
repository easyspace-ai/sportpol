import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useParamsStore } from "@/lib/store";
import { DEFAULT_PARAMS } from "@/lib/defaults";
import type { PriceTier } from "@/lib/types";

export function SettingsTab() {
  const { params, setParams, reset } = useParamsStore();

  const updateTier = (id: PriceTier, patch: Partial<(typeof params.tiers)[number]>) => {
    setParams({
      tiers: params.tiers.map((t) => (t.id === id ? { ...t, ...patch } : t)),
    });
  };

  const toggleLeague = (lg: "NBA" | "NCAAB") => {
    const has = params.leagues.includes(lg);
    const next = has ? params.leagues.filter((x) => x !== lg) : [...params.leagues, lg];
    if (next.length === 0) return;
    setParams({ leagues: next });
  };

  return (
    <div className="space-y-6">
      <section className="rounded-xl border bg-card p-5">
        <h3 className="text-sm font-semibold">资金与风控</h3>
        <div className="mt-4 grid grid-cols-2 gap-4 md:grid-cols-3">
          <Field
            label="当日资金占比 %"
            value={params.dailyBudgetPct}
            onChange={(v) => setParams({ dailyBudgetPct: v })}
          />
          <Field
            label="全局止盈 %"
            value={params.globalTakeProfitPct}
            onChange={(v) => setParams({ globalTakeProfitPct: v })}
          />
          <Field
            label="默认止损 %"
            value={params.defaultStopLossPct}
            onChange={(v) => setParams({ defaultStopLossPct: v })}
          />
          <Field
            label="价差上限"
            step={0.005}
            value={params.maxSpread}
            onChange={(v) => setParams({ maxSpread: v })}
          />
          <Field
            label="深度倍数"
            value={params.minDepthMultiplier}
            onChange={(v) => setParams({ minDepthMultiplier: v })}
          />
          <Field
            label="刷新频率（秒）"
            value={params.refreshIntervalSec}
            onChange={(v) => setParams({ refreshIntervalSec: Math.max(5, v) })}
          />
        </div>
      </section>

      <section className="rounded-xl border bg-card p-5">
        <h3 className="text-sm font-semibold">联赛</h3>
        <div className="mt-3 flex gap-2">
          {(["NBA", "NCAAB"] as const).map((lg) => {
            const active = params.leagues.includes(lg);
            return (
              <Button
                key={lg}
                variant={active ? "default" : "outline"}
                size="sm"
                onClick={() => toggleLeague(lg)}
              >
                {lg}
              </Button>
            );
          })}
        </div>
      </section>

      <section className="rounded-xl border bg-card p-5">
        <h3 className="text-sm font-semibold">价格区间</h3>
        <p className="mt-1 text-xs text-muted-foreground">
          按 YES 价格中位数将赛事分入 A/B/C 三个区间，资金按区间占比分配。
        </p>
        <div className="mt-4 space-y-4">
          {params.tiers.map((t) => (
            <div key={t.id} className="grid grid-cols-2 gap-3 rounded-lg border p-3 md:grid-cols-5">
              <div>
                <Label className="text-xs text-muted-foreground">区间</Label>
                <div className="mt-1 font-semibold">
                  {t.id} · {t.label}
                </div>
              </div>
              <Field
                label="下限"
                step={0.01}
                value={t.min}
                onChange={(v) => updateTier(t.id, { min: v })}
              />
              <Field
                label="上限"
                step={0.01}
                value={t.max}
                onChange={(v) => updateTier(t.id, { max: v })}
              />
              <Field
                label="资金占比 %"
                value={t.allocPct}
                onChange={(v) => updateTier(t.id, { allocPct: v })}
              />
              <Field
                label="默认止损 %"
                value={t.defaultStopLoss}
                onChange={(v) => updateTier(t.id, { defaultStopLoss: v })}
              />
            </div>
          ))}
        </div>
      </section>

      <div className="flex justify-end gap-2">
        <Button variant="outline" onClick={reset}>
          重置为默认
        </Button>
        <Button
          onClick={() => setParams(DEFAULT_PARAMS)}
          variant="ghost"
          className="hidden"
        >
          noop
        </Button>
      </div>
    </div>
  );
}

function Field({
  label,
  value,
  onChange,
  step = 1,
}: {
  label: string;
  value: number;
  onChange: (v: number) => void;
  step?: number;
}) {
  return (
    <div>
      <Label className="text-xs text-muted-foreground">{label}</Label>
      <Input
        type="number"
        step={step}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        className="mt-1 tabular-nums"
      />
    </div>
  );
}