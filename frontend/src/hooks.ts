import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "./api";

/** Stale-while-revalidate cache shared across components: instant back-navigation, background refresh.
 * `raw` is the response text: an identical refresh keeps the cached object, so React skips the render. */
const cache = new Map<string, { data: any; raw: string; ts: number }>();
const inflight = new Map<string, Promise<{ data: any; raw: string }>>();

export function invalidate(prefix: string) {
  for (const k of cache.keys()) if (k.startsWith(prefix)) cache.delete(k);
}

/**
 * Fetches `path` and, with `refreshMs`, keeps it fresh. Polling adapts: every refresh that returns the same
 * data stretches the interval (up to 4× `refreshMs`), a change snaps it back, and nothing is fetched while the
 * tab is hidden.
 */
export function useApi<T>(path: string | null, opts: { refreshMs?: number; staleMs?: number } = {}) {
  const { refreshMs, staleMs = 15000 } = opts;
  const cached = path ? cache.get(path) : undefined;
  const [data, setData] = useState<T | undefined>(cached?.data);
  const [error, setError] = useState<Error | null>(null);
  const [loading, setLoading] = useState(!cached);
  const pathRef = useRef(path);
  pathRef.current = path;

  /** Resolves to whether the data changed. */
  const load = useCallback(async (force = false): Promise<boolean> => {
    if (!path) return false;
    const hit = cache.get(path);
    if (hit && !force && Date.now() - hit.ts < staleMs) { setData(hit.data); setLoading(false); return false; }
    try {
      let p = inflight.get(path);
      if (!p) { p = api.getRaw(path); inflight.set(path, p); }
      const r = await p;
      const prev = cache.get(path);
      const same = prev?.raw === r.raw;
      const d = same ? prev!.data : r.data;
      cache.set(path, { data: d, raw: r.raw, ts: Date.now() });
      if (pathRef.current === path) { setData(d); setError(null); }
      return !same;
    } catch (e) {
      if (pathRef.current === path) setError(e as Error);
      return false;
    } finally {
      inflight.delete(path);
      if (pathRef.current === path) setLoading(false);
    }
  }, [path, staleMs]);

  useEffect(() => {
    if (!path) return;
    const hit = cache.get(path);
    setData(hit?.data);
    setLoading(!hit);
    load(!!hit);
  }, [path, load]);

  useEffect(() => {
    if (!refreshMs || !path) return;
    let timer = 0, delay = refreshMs, busy = false, stopped = false;
    const tick = async () => {
      timer = 0;
      if (document.hidden || busy) return; // visibilitychange restarts the loop
      busy = true;
      const changed = await load(true);
      busy = false;
      if (stopped) return;
      delay = changed ? refreshMs : Math.min(Math.round(delay * 1.5), refreshMs * 4);
      timer = window.setTimeout(tick, delay);
    };
    const visible = () => {
      if (document.hidden || busy) return;
      clearTimeout(timer);
      delay = refreshMs;
      tick();
    };
    timer = window.setTimeout(tick, refreshMs);
    document.addEventListener("visibilitychange", visible);
    return () => { stopped = true; clearTimeout(timer); document.removeEventListener("visibilitychange", visible); };
  }, [refreshMs, path, load]);

  return { data, error, loading, reload: () => load(true), setData };
}

/** Subscribe to a Server-Sent Events stream; auto-reconnects (EventSource default). */
export function useEventSource(url: string | null, onMessage: (ev: any) => void) {
  const handler = useRef(onMessage);
  handler.current = onMessage;
  useEffect(() => {
    if (!url) return;
    const es = new EventSource(url, { withCredentials: true });
    es.onmessage = (m) => { try { handler.current(JSON.parse(m.data)); } catch { /* ignore */ } };
    return () => es.close();
  }, [url]);
}

/** Animated number (rAF tween, honours reduced motion). */
export function useTween(target: number | null | undefined, durationMs = 700): number | null {
  const [v, setV] = useState<number | null>(target ?? null);
  const from = useRef<number>(target ?? 0);
  useEffect(() => {
    if (target == null) { setV(null); return; }
    const reduce = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    const start = from.current ?? 0;
    if (reduce || start === target) { setV(target); from.current = target; return; }
    const t0 = performance.now();
    let raf = 0;
    const step = (t: number) => {
      const k = Math.min(1, (t - t0) / durationMs);
      const e = 1 - Math.pow(1 - k, 3);
      const cur = start + (target - start) * e;
      setV(cur);
      from.current = cur;
      if (k < 1) raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, [target, durationMs]);
  return v;
}

export function useDebounced<T>(value: T, ms = 250): T {
  const [v, setV] = useState(value);
  useEffect(() => { const id = setTimeout(() => setV(value), ms); return () => clearTimeout(id); }, [value, ms]);
  return v;
}

export function useLocalState<T>(key: string, initial: T): [T, (v: T) => void] {
  const [v, setV] = useState<T>(() => {
    try { const s = localStorage.getItem(key); return s ? (JSON.parse(s) as T) : initial; } catch { return initial; }
  });
  const set = useCallback((nv: T) => { setV(nv); try { localStorage.setItem(key, JSON.stringify(nv)); } catch { /* ignore */ } }, [key]);
  return [v, set];
}

/** Server modules enabled by ARL_FEATURES. Until /api/health answers (or on a lab older than
 * ARL_FEATURES) every module counts as on. Shares the header's cached health request. */
export function useFeatures(): (feature?: string) => boolean {
  const { data } = useApi<{ features?: string[] }>("/api/health", { refreshMs: 5000, staleMs: 2000 });
  return (feature) => !feature || !data?.features || data.features.includes(feature);
}
