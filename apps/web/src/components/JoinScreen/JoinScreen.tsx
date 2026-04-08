import { FormEvent, useState } from 'react';

type Props = {
  defaultSessionId?: string;
  onJoin: (sessionId: string, accessToken: string) => void;
};

function looksLikeJwt(token: string): boolean {
  const parts = token.split('.');
  return parts.length === 3 && parts.every((p) => p.length > 0);
}

export function JoinScreen({ defaultSessionId = 'demo-room', onJoin }: Props) {
  const [sessionId, setSessionId] = useState(defaultSessionId);
  const [accessToken, setAccessToken] = useState('');
  const [error, setError] = useState<string | null>(null);

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    const sid = sessionId.trim();
    const tok = accessToken.trim();
    if (!sid) {
      setError('Enter a session or room id.');
      return;
    }
    if (!tok) {
      setError('Paste an access token from POST /api/v1/auth/login.');
      return;
    }
    if (!looksLikeJwt(tok)) {
      setError('Token does not look like a JWT (expect three dot-separated segments).');
      return;
    }
    onJoin(sid, tok);
  }

  return (
    <div className="flex min-h-screen flex-col items-center justify-center px-4">
      <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900/80 p-8 shadow-2xl shadow-black/40 backdrop-blur">
        <div className="mb-8 text-center">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-indigo-400">VT-Meeting</p>
          <h1 className="mt-2 text-2xl font-semibold text-white">Join interview</h1>
          <p className="mt-2 text-sm text-slate-400">Enter the room id and your API access token.</p>
        </div>
        <form onSubmit={handleSubmit} className="flex flex-col gap-5">
          <div>
            <label htmlFor="session" className="mb-1.5 block text-sm font-medium text-slate-300">
              Session / room id
            </label>
            <input
              id="session"
              name="session"
              value={sessionId}
              onChange={(e) => {
                setSessionId(e.target.value);
              }}
              autoComplete="off"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-slate-100 outline-none ring-indigo-500/0 transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/30"
              placeholder="e.g. demo-room"
            />
          </div>
          <div>
            <label htmlFor="token" className="mb-1.5 block text-sm font-medium text-slate-300">
              Access token
            </label>
            <textarea
              id="token"
              name="token"
              value={accessToken}
              onChange={(e) => {
                setAccessToken(e.target.value);
              }}
              rows={4}
              autoComplete="off"
              className="w-full resize-y rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 font-mono text-xs leading-relaxed text-slate-100 outline-none ring-indigo-500/0 transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/30"
              placeholder="JWT from login"
            />
          </div>
          {error && (
            <p className="rounded-lg border border-red-900/60 bg-red-950/40 px-3 py-2 text-sm text-red-200" role="alert">
              {error}
            </p>
          )}
          <button
            type="submit"
            className="rounded-lg bg-indigo-600 px-4 py-3 text-sm font-semibold text-white shadow-lg shadow-indigo-900/30 transition hover:bg-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-400"
          >
            Join call
          </button>
        </form>
      </div>
    </div>
  );
}
