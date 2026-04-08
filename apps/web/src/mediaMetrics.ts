/**
 * Lightweight client-side counters for media/TURN/ICE observability (browser has no Prometheus).
 * Exposed on `window.__vtMediaMetrics` for debugging and future RUM export.
 */

export type MediaMetricSnapshot = Record<string, number>;

const counts: Record<string, number> = {};

declare global {
  interface Window {
    __vtMediaMetrics?: {
      bump: (name: string, delta?: number) => void;
      snapshot: () => MediaMetricSnapshot;
      reset: () => void;
    };
  }
}

export function bumpMediaMetric(name: string, delta: number = 1): void {
  counts[name] = (counts[name] ?? 0) + delta;
}

export function getMediaMetricsSnapshot(): MediaMetricSnapshot {
  return { ...counts };
}

export function resetMediaMetrics(): void {
  for (const k of Object.keys(counts)) {
    counts[k] = 0;
  }
}

if (typeof window !== 'undefined') {
  window.__vtMediaMetrics = {
    bump: bumpMediaMetric,
    snapshot: getMediaMetricsSnapshot,
    reset: resetMediaMetrics,
  };
}
