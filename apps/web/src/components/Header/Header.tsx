type Props = {
  sessionName: string;
  /** Elapsed seconds since connected; null before connect. */
  callDurationSec: number | null;
  /** Optional logo URL (branding). */
  logoUrl?: string | null;
};

function formatDuration(totalSec: number): string {
  const m = Math.floor(totalSec / 60);
  const s = totalSec % 60;
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

export function Header({ sessionName, callDurationSec, logoUrl }: Props) {
  return (
    <header className="flex h-14 shrink-0 items-center justify-between border-b border-slate-800/80 bg-slate-900/90 px-4 backdrop-blur">
      <div className="flex min-w-0 items-center gap-3">
        {logoUrl ? (
          <img src={logoUrl} alt="" className="h-8 max-w-[140px] object-contain object-left" />
        ) : (
          <span className="text-sm font-semibold tracking-tight text-white">VT-Meeting</span>
        )}
        <span className="truncate text-sm text-slate-400" title={sessionName}>
          {sessionName}
        </span>
      </div>
      <div className="flex items-center gap-2 tabular-nums">
        <span className="text-xs font-medium uppercase tracking-wider text-slate-500">Timer</span>
        <span className="rounded-md bg-slate-800 px-2.5 py-1 text-sm text-slate-100">
          {callDurationSec != null ? formatDuration(callDurationSec) : '—:—'}
        </span>
      </div>
    </header>
  );
}
