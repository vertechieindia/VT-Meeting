/**
 * Client configuration: only VITE_* variables are exposed to the browser (Vite).
 * Copy .env.example to .env and set values for local development.
 */
function required(name: string, value: string | undefined): string {
  if (value === undefined || value === '') {
    throw new Error(`Missing required environment variable: ${name}`);
  }
  return value;
}

export const config = {
  /** HTTP API (FastAPI) — public URL as seen by the browser */
  apiBaseUrl: required('VITE_API_BASE_URL', import.meta.env.VITE_API_BASE_URL),
  /** WebSocket URL for realtime (Go) — wss:// in production */
  realtimeWsUrl: required('VITE_REALTIME_WS_URL', import.meta.env.VITE_REALTIME_WS_URL),
  /**
   * Verbose media console logs (token expiry hints, ICE samples). Default off for scale;
   * set `VITE_DEBUG_MEDIA=true` in `.env` for investigations.
   */
  debugMedia: import.meta.env.VITE_DEBUG_MEDIA === 'true',
};
