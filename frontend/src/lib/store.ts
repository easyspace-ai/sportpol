import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import type { GlobalParams, Market, Position, WalletState } from "./types";
import { DEFAULT_PARAMS, STORAGE_KEY } from "./defaults";

interface ParamsStore {
  params: GlobalParams;
  setParams: (p: Partial<GlobalParams>) => void;
  reset: () => void;
}

export const useParamsStore = create<ParamsStore>()(
  persist(
    (set) => ({
      params: DEFAULT_PARAMS,
      setParams: (p) =>
        set((s) => ({
          params: { ...s.params, ...p },
        })),
      reset: () => set({ params: DEFAULT_PARAMS }),
    }),
    {
      name: STORAGE_KEY,
      storage: createJSONStorage(() =>
        typeof window !== "undefined" ? window.localStorage : (undefined as unknown as Storage),
      ),
    },
  ),
);

interface WalletStore extends WalletState {
  setWallet: (w: Partial<WalletState>) => void;
  disconnect: () => void;
}

export const useWalletStore = create<WalletStore>((set) => ({
  address: null,
  accountId: null,
  accountLabel: null,
  usdcBalance: 0,
  portfolioValue: 0,
  balanceNote: null,
  setWallet: (w) => set((s) => ({ ...s, ...w })),
  disconnect: () =>
    set({
      address: null,
      accountId: null,
      accountLabel: null,
      usdcBalance: 0,
      portfolioValue: 0,
      balanceNote: null,
    }),
}));

interface MarketStore {
  markets: Market[];
  openPrices: Record<string, number>;
  lastUpdated: number | null;
  loading: boolean;
  error: string | null;
  setMarkets: (m: Market[]) => void;
  patchMarket: (id: string, patch: Partial<Market>) => void;
  setLoading: (b: boolean) => void;
  setError: (e: string | null) => void;
}

export const useMarketStore = create<MarketStore>((set) => ({
  markets: [],
  openPrices: {},
  lastUpdated: null,
  loading: false,
  error: null,
  setMarkets: (m) =>
    set((s) => {
      const newOpens = { ...s.openPrices };
      for (const mk of m) {
        if (!(mk.id in newOpens)) newOpens[mk.id] = mk.midPrice;
      }
      return { markets: m, openPrices: newOpens, lastUpdated: Date.now() };
    }),
  patchMarket: (id, patch) =>
    set((s) => ({
      markets: s.markets.map((m) => (m.id === id ? { ...m, ...patch } : m)),
    })),
  setLoading: (b) => set({ loading: b }),
  setError: (e) => set({ error: e }),
}));

interface PositionsStore {
  positions: Position[];
  open: (p: Position) => void;
  patch: (marketId: string, patch: Partial<Position>) => void;
  /** Replace list from GET /positions (live hydrate). */
  replaceFromBackend: (list: Position[]) => void;
  closeOne: (marketId: string) => void;
  closeAll: () => void;
}

export const usePositionsStore = create<PositionsStore>((set) => ({
  positions: [],
  open: (p) =>
    set((s) => ({
      positions: s.positions.find((x) => x.marketId === p.marketId)
        ? s.positions
        : [...s.positions, p],
    })),
  replaceFromBackend: (list) => set({ positions: list }),
  patch: (marketId, patch) =>
    set((s) => ({
      positions: s.positions.map((p) => (p.marketId === marketId ? { ...p, ...patch } : p)),
    })),
  closeOne: (marketId) =>
    set((s) => ({
      positions: s.positions.map((p) =>
        p.marketId === marketId ? { ...p, status: "sold" } : p,
      ),
    })),
  closeAll: () =>
    set((s) => ({
      positions: s.positions.map((p) =>
        p.status === "bought" ? { ...p, status: "sold" } : p,
      ),
    })),
}));