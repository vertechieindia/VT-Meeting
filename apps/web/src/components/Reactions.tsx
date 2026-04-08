import type { FloatingReaction } from '../hooks/useRealtimeReactions';

const EMOJIS = ['👍', '👏', '✋', '❌', '🎉'] as const;

type Props = {
  sendReaction: (reaction: string) => void;
  items: FloatingReaction[];
  wsState: string;
  disabled?: boolean;
};

export function Reactions({ sendReaction, items, wsState, disabled }: Props) {
  const canSend = !disabled && wsState === 'open';

  return (
    <div className="relative min-h-[10rem]">
      <div className="flex flex-wrap items-center justify-center gap-2" aria-label="Reactions">
        {EMOJIS.map((r) => (
          <button
            key={r}
            type="button"
            title={`Send ${r}`}
            disabled={!canSend}
            onClick={() => {
              sendReaction(r);
            }}
            className="rounded-lg border border-slate-700/80 bg-slate-900/90 px-2.5 py-1.5 text-2xl leading-none text-white shadow-lg transition hover:scale-110 hover:border-indigo-500/50 disabled:cursor-not-allowed disabled:opacity-40"
          >
            {r}
          </button>
        ))}
      </div>
      <p className="mt-2 text-center text-xs text-slate-500">
        Realtime: {wsState}
        {!canSend && wsState !== 'connecting' && wsState !== 'idle' ? ' — connect to send' : ''}
      </p>
      <div className="pointer-events-none absolute inset-0 overflow-hidden" aria-hidden>
        {items.map((it) => (
          <div
            key={it.id}
            className="vt-reaction-float absolute bottom-10 text-3xl text-white drop-shadow-md"
            style={{ left: `${it.leftPct}%` }}
            title={
              it.userDisplayName
                ? `${it.userDisplayName} (${it.userId})`
                : it.userId
                  ? `From ${it.userId}`
                  : undefined
            }
          >
            {it.reaction}
          </div>
        ))}
      </div>
    </div>
  );
}
