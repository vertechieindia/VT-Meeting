import { ConnectionQuality, DisconnectReason, Room, RoomEvent } from 'livekit-client';
import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
} from 'react';

import { config } from '../config';
import { bumpMediaMetric } from '../mediaMetrics';

export type MediaCallHandle = {
  connect: () => void;
  disconnect: () => void;
  toggleCamera: () => void;
};

export type UIState =
  | 'idle'
  | 'fetching_token'
  | 'connecting'
  | 'connected'
  | 'reconnecting'
  | 'disconnected'
  | 'error';

export type MediaCallProps = {
  sessionId: string;
  accessToken: string;
  /** When true, connect() runs once on mount (Join → Call flow). */
  autoConnect?: boolean;
  /** Hide legacy debug panel; use with Call UI chrome. */
  compact?: boolean;
  /** Active LiveKit room after successful join (null when disconnected / failed). */
  onRoomChange?: (room: Room | null) => void;
  /** Fired when connection state or recoverable error changes (for loading overlays). */
  onMediaStateChange?: (state: UIState, error: string | null) => void;
};

type LiveKitTokenJson = {
  token: string;
  url: string;
  expires_in_seconds: number;
  refresh_after_seconds: number;
};

type TurnJson = {
  username: string;
  credential: string;
  ttl: number;
  uris: string[];
  refresh_after_seconds: number;
};

const MAX_RECONNECT_ATTEMPTS = 10;
const CAMERA_DEBOUNCE_MS = 400;
const ICE_FAILURE_COOLDOWN_MS = 8_000;
/** Jitter applied before TURN refetch during ICE recovery (±15% of a short base delay). */
const TURN_REFRESH_JITTER_BASE_MS = 400;

const NEAR_EXPIRY_LOG_SKEW_SEC = 120;

function parseJwtSub(jwt: string): string {
  try {
    const parts = jwt.split('.');
    if (parts.length < 2) return '';
    const json = atob(parts[1].replace(/-/g, '+').replace(/_/g, '/'));
    const p = JSON.parse(json) as { sub?: string };
    return p.sub ?? '';
  } catch {
    return '';
  }
}

function parseJwtExpUnix(jwt: string): number | null {
  try {
    const parts = jwt.split('.');
    if (parts.length < 2) return null;
    const json = atob(parts[1].replace(/-/g, '+').replace(/_/g, '/'));
    const p = JSON.parse(json) as { exp?: number };
    return typeof p.exp === 'number' ? p.exp : null;
  } catch {
    return null;
  }
}

function jitterMs(base: number, fraction: number): number {
  const d = base * fraction;
  return Math.max(0, Math.round(base + (Math.random() * 2 - 1) * d));
}

const DISCONNECT_CLASS: Partial<Record<DisconnectReason, string>> = {
  [DisconnectReason.CLIENT_INITIATED]: 'client_initiated',
  [DisconnectReason.SERVER_SHUTDOWN]: 'sfu_restart',
  [DisconnectReason.ROOM_DELETED]: 'sfu_restart',
  [DisconnectReason.MIGRATION]: 'sfu_restart',
  [DisconnectReason.ROOM_CLOSED]: 'sfu_restart',
  [DisconnectReason.SIGNAL_CLOSE]: 'network_drop',
  [DisconnectReason.CONNECTION_TIMEOUT]: 'network_drop',
  [DisconnectReason.MEDIA_FAILURE]: 'network_drop',
  [DisconnectReason.STATE_MISMATCH]: 'network_drop',
  [DisconnectReason.UNKNOWN_REASON]: 'network_drop',
  [DisconnectReason.JOIN_FAILURE]: 'token_or_join_failure',
};

/** Coarse classification for reconnect telemetry. */
function classifyDisconnect(reason: DisconnectReason | undefined): string {
  if (reason === undefined) return 'unknown';
  return DISCONNECT_CLASS[reason] ?? 'other';
}

function debounceTrailing<T extends (...args: never[]) => void>(fn: T, ms: number): T {
  let t: ReturnType<typeof setTimeout> | undefined;
  return ((...args: Parameters<T>) => {
    if (t) clearTimeout(t);
    t = setTimeout(() => {
      t = undefined;
      fn(...args);
    }, ms);
  }) as T;
}

type WithPc = { pc: RTCPeerConnection };

async function sampleRelayCandidateShare(room: Room): Promise<void> {
  const pcm = room.engine.pcManager;
  if (!pcm) return;
  const pub = pcm.publisher as unknown as WithPc | undefined;
  if (!pub?.pc) return;
  try {
    const report: RTCStatsReport = await pub.pc.getStats();
    let relay = 0;
    let host = 0;
    let srflx = 0;
    report.forEach((r: RTCStats) => {
      if (r.type !== 'local-candidate' && r.type !== 'remote-candidate') return;
      const ct = (r as { candidateType?: string }).candidateType;
      if (ct === 'relay') relay += 1;
      else if (ct === 'host') host += 1;
      else if (ct === 'srflx') srflx += 1;
    });
    const total = relay + host + srflx;
    const relayShare = total > 0 ? relay / total : 0;
    bumpMediaMetric('turn_stats_sample_total');
    bumpMediaMetric('turn_relay_candidates', relay);
    if (config.debugMedia) {
      console.info('[media] metric turn_fallback_rate_sample', {
        relay_share: Number(relayShare.toFixed(3)),
        relay,
        host,
        srflx,
      });
    }
  } catch {
    /* ignore */
  }
}

/**
 * LiveKit room: no periodic full reconnect; TURN refresh on ICE/PC failure with jitter;
 * bounded reconnect backoff; metrics on window.__vtMediaMetrics.
 */
/* eslint-disable max-lines-per-function -- room lifecycle, metrics, ICE/TURN recovery */
export const MediaCall = forwardRef<MediaCallHandle, MediaCallProps>(function MediaCall(
  {
    sessionId,
    accessToken,
    autoConnect = false,
    compact = false,
    onRoomChange,
    onMediaStateChange,
  },
  ref,
) {
  const roomRef = useRef<Room | null>(null);
  const reconnectAttemptRef = useRef(0);
  const timersRef = useRef<ReturnType<typeof setTimeout>[]>([]);
  const traceIdRef = useRef(crypto.randomUUID());
  const iceRecoveryInFlightRef = useRef(false);
  const lastIceRecoveryAtRef = useRef(0);
  const detachIceRef = useRef<(() => void) | null>(null);
  const debouncedCamToggleRef = useRef<(() => void) | null>(null);
  const jwtNearExpiryLoggedRef = useRef(false);
  /** When true, next Disconnected event should not auto-reconnect (manual or unmount). */
  const suppressReconnectRef = useRef(false);
  const connectInFlightRef = useRef(false);
  const [ui, setUi] = useState<UIState>('idle');
  const [error, setError] = useState<string | null>(null);

  const userId = parseJwtSub(accessToken);

  useEffect(() => {
    onMediaStateChange?.(ui, error);
  }, [ui, error, onMediaStateChange]);

  const logAlways = useCallback(
    (msg: string, extra?: Record<string, unknown>) => {
      console.info(`[media] ${msg}`, {
        trace_id: traceIdRef.current,
        session_id: sessionId,
        user_id: userId || undefined,
        room_name: sessionId,
        ...extra,
      });
    },
    [sessionId, userId],
  );

  const logDebug = useCallback(
    (msg: string, extra?: Record<string, unknown>) => {
      if (!config.debugMedia) return;
      logAlways(msg, extra);
    },
    [logAlways],
  );

  const clearTimers = useCallback(() => {
    for (const t of timersRef.current) {
      clearTimeout(t);
    }
    timersRef.current = [];
  }, []);

  const scheduleJwtNearExpiryLog = useCallback(
    (livekitJwt: string) => {
      jwtNearExpiryLoggedRef.current = false;
      const exp = parseJwtExpUnix(livekitJwt);
      if (exp == null) return;
      const nowSec = Math.floor(Date.now() / 1000);
      const secondsLeft = exp - nowSec;
      if (secondsLeft <= NEAR_EXPIRY_LOG_SKEW_SEC) {
        jwtNearExpiryLoggedRef.current = true;
        bumpMediaMetric('livekit_jwt_near_expiry_logged_total');
        logAlways('livekit_jwt_near_expiry', {
          seconds_left: secondsLeft,
          metric: 'livekit_jwt_near_expiry_logged_total',
        });
        return;
      }
      const fireInMs = Math.max(0, (secondsLeft - NEAR_EXPIRY_LOG_SKEW_SEC) * 1000);
      const tid = setTimeout(() => {
        if (jwtNearExpiryLoggedRef.current) return;
        jwtNearExpiryLoggedRef.current = true;
        bumpMediaMetric('livekit_jwt_near_expiry_logged_total');
        logAlways('livekit_jwt_near_expiry', {
          seconds_left: NEAR_EXPIRY_LOG_SKEW_SEC,
          metric: 'livekit_jwt_near_expiry_logged_total',
        });
      }, fireInMs);
      timersRef.current.push(tid);
    },
    [logAlways],
  );

  const fetchLivekitToken = useCallback(async () => {
    const headers = { Authorization: `Bearer ${accessToken}` };
    const tkRes = await fetch(
      `${config.apiBaseUrl}/api/v1/sessions/${encodeURIComponent(sessionId)}/livekit-token`,
      { method: 'POST', headers },
    );
    if (!tkRes.ok) {
      throw new Error(await tkRes.text());
    }
    bumpMediaMetric('livekit_room_token_fetch_total');
    return (await tkRes.json()) as LiveKitTokenJson;
  }, [accessToken, sessionId]);

  const fetchTurnIceServers = useCallback(async (): Promise<RTCIceServer[] | undefined> => {
    const headers = { Authorization: `Bearer ${accessToken}` };
    const turnRes = await fetch(
      `${config.apiBaseUrl}/api/v1/sessions/${encodeURIComponent(sessionId)}/turn-credentials`,
      { method: 'POST', headers },
    );
    if (!turnRes.ok) {
      logDebug('turn_skipped', { status: turnRes.status });
      return undefined;
    }
    const turn = (await turnRes.json()) as TurnJson;
    bumpMediaMetric('turn_credentials_fetched_total');
    logDebug('turn_fetched', { refresh_after_s: turn.refresh_after_seconds, ttl: turn.ttl });
    return turn.uris.map((u) => ({
      urls: u,
      username: turn.username,
      credential: turn.credential,
    }));
  }, [accessToken, sessionId, logDebug]);

  const refreshTurnAndRestartIce = useCallback(
    async (room: Room, reason: string) => {
      const now = Date.now();
      if (iceRecoveryInFlightRef.current || now - lastIceRecoveryAtRef.current < ICE_FAILURE_COOLDOWN_MS) {
        logDebug('ice_recovery_skipped', { reason, cooldown: true });
        return;
      }
      iceRecoveryInFlightRef.current = true;
      lastIceRecoveryAtRef.current = now;
      try {
        const preDelay = jitterMs(TURN_REFRESH_JITTER_BASE_MS, 0.15);
        await new Promise((r) => setTimeout(r, preDelay));
        const iceServers = await fetchTurnIceServers();
        bumpMediaMetric('turn_ice_recovery_refresh_total');
        if (!iceServers?.length) {
          logAlways('ice_recovery_no_turn', { reason });
          return;
        }
        const rtcConfig: RTCConfiguration = { iceServers };
        const pcm = room.engine.pcManager;
        if (!pcm) {
          logAlways('ice_recovery_no_pc_manager', { reason });
          return;
        }
        const transports = [pcm.publisher, pcm.subscriber].filter(Boolean) as unknown as WithPc[];
        let restarts = 0;
        for (const tr of transports) {
          const pc = tr.pc;
          try {
            pc.setConfiguration(rtcConfig);
            if (pc.iceConnectionState === 'failed' || pc.iceConnectionState === 'disconnected') {
              pc.restartIce();
              restarts += 1;
            }
          } catch (e: unknown) {
            logAlways('ice_recovery_pc_error', { reason, message: String(e) });
          }
        }
        bumpMediaMetric('ice_restart_total', restarts);
        logAlways('ice_recovery_applied', {
          reason,
          transports: transports.length,
          ice_restart_count: restarts,
          metric: 'ice_restart_total',
        });
      } finally {
        iceRecoveryInFlightRef.current = false;
      }
    },
    [fetchTurnIceServers, logAlways, logDebug],
  );

  const attachPeerFailureHandlers = useCallback(
    (room: Room) => {
      detachIceRef.current?.();
      detachIceRef.current = null;
      const pcm = room.engine.pcManager;
      if (!pcm) return;
      const cleanups: Array<() => void> = [];
      const watch = (label: string, getTransport: () => WithPc | undefined) => {
        const tr = getTransport();
        if (!tr) return;
        const { pc } = tr;
        const onIce = () => {
          if (pc.iceConnectionState === 'failed') {
            logAlways('ice_connection_failed', { label, state: pc.iceConnectionState });
            void refreshTurnAndRestartIce(room, `ice_failed:${label}`);
          }
        };
        const onConn = () => {
          if (pc.connectionState === 'failed') {
            logAlways('pc_connection_failed', { label, state: pc.connectionState });
            void refreshTurnAndRestartIce(room, `pc_failed:${label}`);
          }
        };
        pc.addEventListener('iceconnectionstatechange', onIce);
        pc.addEventListener('connectionstatechange', onConn);
        cleanups.push(() => {
          pc.removeEventListener('iceconnectionstatechange', onIce);
          pc.removeEventListener('connectionstatechange', onConn);
        });
      };
      watch('publisher', () => pcm.publisher as unknown as WithPc);
      watch('subscriber', () => (pcm.subscriber ? (pcm.subscriber as unknown as WithPc) : undefined));

      detachIceRef.current = () => {
        for (const c of cleanups) {
          c();
        }
        detachIceRef.current = null;
      };
    },
    [logAlways, refreshTurnAndRestartIce],
  );

  const connectRef = useRef<() => Promise<void>>(() => Promise.resolve());

  const connectInternal = useCallback(async () => {
    if (connectInFlightRef.current) {
      return;
    }
    connectInFlightRef.current = true;
    try {
    clearTimers();
    debouncedCamToggleRef.current = null;
    setError(null);
    suppressReconnectRef.current = false;
    setUi((s) => (s === 'reconnecting' ? s : 'fetching_token'));
    const [tk, iceServers] = await Promise.all([fetchLivekitToken(), fetchTurnIceServers()]);
    setUi('connecting');

    const prev = roomRef.current;
    roomRef.current = null;
    detachIceRef.current?.();
    if (prev) {
      suppressReconnectRef.current = true;
      const r = prev as unknown as { removeAllListeners?: () => void };
      r.removeAllListeners?.();
      await prev.disconnect(true);
    }

    const room = new Room();
    roomRef.current = room;

    room.on(RoomEvent.Disconnected, (reason?: DisconnectReason) => {
      if (suppressReconnectRef.current) {
        suppressReconnectRef.current = false;
        setUi('disconnected');
        logAlways('disconnected_suppressed');
        return;
      }
      const bucket = classifyDisconnect(reason);
      logAlways('room_disconnected', {
        reason,
        reconnect_class: bucket,
      });
      setUi('disconnected');
      const attempt = reconnectAttemptRef.current;
      if (attempt >= MAX_RECONNECT_ATTEMPTS) {
        setError('Connection lost — too many retries. Please reconnect manually.');
        setUi('error');
        onRoomChange?.(null);
        logAlways('reconnect_aborted_max_retries', {
          max: MAX_RECONNECT_ATTEMPTS,
          reconnect_class: bucket,
        });
        return;
      }
      const delayMs = Math.min(30_000, 1000 * 2 ** attempt);
      reconnectAttemptRef.current = attempt + 1;
      setUi('reconnecting');
      const t = setTimeout(() => {
        logAlways('reconnect_backoff', {
          attempt,
          delayMs,
          reconnect_class: bucket,
          trace_id: traceIdRef.current,
        });
        void connectRef.current().catch((e: unknown) => {
          setError(e instanceof Error ? e.message : String(e));
          setUi('error');
        });
      }, delayMs);
      timersRef.current.push(t);
    });

    room.on(RoomEvent.Connected, () => {
      reconnectAttemptRef.current = 0;
      setUi('connected');
      logAlways('room_connected');
      attachPeerFailureHandlers(room);
      void sampleRelayCandidateShare(room);
      onRoomChange?.(room);
    });

    room.on(RoomEvent.Reconnecting, () => {
      logDebug('room_reconnecting_sdk');
    });

    room.on(RoomEvent.Reconnected, () => {
      logDebug('room_reconnected_sdk');
      attachPeerFailureHandlers(room);
      void sampleRelayCandidateShare(room);
    });

    room.on(RoomEvent.ConnectionQualityChanged, (quality: ConnectionQuality, p) => {
      if (p.isLocal && quality === ConnectionQuality.Poor) {
        logDebug('connection_quality_poor', { quality });
      }
    });

    try {
      await room.connect(tk.url, tk.token, {
        rtcConfig: iceServers?.length ? { iceServers } : undefined,
      });

      scheduleJwtNearExpiryLog(tk.token);

      await room.localParticipant.setCameraEnabled(true).catch((e: unknown) => {
        logAlways('camera_enable_failed', { message: String(e) });
        setError((x) => x ?? 'Camera error — check permissions');
      });
      await room.localParticipant.setMicrophoneEnabled(true).catch((e: unknown) => {
        logAlways('mic_enable_failed', { message: String(e) });
      });

      debouncedCamToggleRef.current = debounceTrailing(() => {
        const r = roomRef.current;
        if (!r) return;
        const next = !r.localParticipant.isCameraEnabled;
        void r.localParticipant.setCameraEnabled(next).catch((e: unknown) => {
          logAlways('camera_toggle_failed', { message: String(e), next });
        });
      }, CAMERA_DEBOUNCE_MS);
    } catch (e: unknown) {
      logAlways('connect_failed', { message: String(e) });
      const failed = roomRef.current;
      roomRef.current = null;
      if (failed) {
        const emitter = failed as unknown as { removeAllListeners?: () => void };
        emitter.removeAllListeners?.();
        void failed.disconnect(true);
      }
      onRoomChange?.(null);
      throw e;
    }
    } finally {
      connectInFlightRef.current = false;
    }
  }, [
    attachPeerFailureHandlers,
    clearTimers,
    fetchLivekitToken,
    fetchTurnIceServers,
    logAlways,
    logDebug,
    onRoomChange,
    scheduleJwtNearExpiryLog,
  ]);

  connectRef.current = connectInternal;

  const connect = useCallback(() => {
    reconnectAttemptRef.current = 0;
    void connectInternal().catch((e: unknown) => {
      setError(e instanceof Error ? e.message : String(e));
      setUi('error');
    });
  }, [connectInternal]);

  const disconnectManual = useCallback(() => {
    clearTimers();
    reconnectAttemptRef.current = 0;
    suppressReconnectRef.current = true;
    detachIceRef.current?.();
    onRoomChange?.(null);
    const r = roomRef.current;
    roomRef.current = null;
    if (r) {
      const emitter = r as unknown as { removeAllListeners?: () => void };
      emitter.removeAllListeners?.();
      void r.disconnect(true);
    }
    setUi('disconnected');
    logAlways('manual_disconnect');
  }, [clearTimers, logAlways, onRoomChange]);

  useImperativeHandle(
    ref,
    () => ({
      connect,
      disconnect: disconnectManual,
      toggleCamera: () => debouncedCamToggleRef.current?.(),
    }),
    [connect, disconnectManual],
  );

  useEffect(() => {
    if (!autoConnect) {
      return;
    }
    void connect();
  }, [autoConnect, connect]);

  useEffect(
    () => () => {
      suppressReconnectRef.current = true;
      clearTimers();
      detachIceRef.current?.();
      onRoomChange?.(null);
      const r = roomRef.current;
      roomRef.current = null;
      if (r) {
        const emitter = r as unknown as { removeAllListeners?: () => void };
        emitter.removeAllListeners?.();
        void r.disconnect(true);
      }
    },
    [clearTimers, onRoomChange],
  );

  if (compact) {
    return null;
  }

  return (
    <section>
      <h2>LiveKit</h2>
      <p>
        State: <strong>{ui}</strong>
      </p>
      {userId && (
        <p>
          User: <code>{userId}</code>
        </p>
      )}
      <p style={{ fontSize: '0.85rem', color: '#555' }}>
        trace: <code>{traceIdRef.current}</code>
        {config.debugMedia ? ' (debug media logs on)' : ''}
      </p>
      {error && (
        <p role="alert" style={{ color: 'crimson' }}>
          {error}
        </p>
      )}
      <p>
        <button type="button" onClick={connect} disabled={ui === 'connecting' || ui === 'fetching_token'}>
          Connect / refresh
        </button>{' '}
        <button
          type="button"
          onClick={() => debouncedCamToggleRef.current?.()}
          disabled={ui !== 'connected'}
        >
          Toggle camera (debounced)
        </button>{' '}
        <button type="button" onClick={disconnectManual}>
          Disconnect
        </button>
      </p>
      <p style={{ fontSize: '0.85rem', color: '#555' }}>
        Metrics: <code>window.__vtMediaMetrics?.snapshot()</code>. Verbose logs:{' '}
        <code>VITE_DEBUG_MEDIA=true</code>. LiveKit refreshes signaling JWT in-session. TURN refetch uses jitter
        before ICE recovery. Auto-reconnect stops after {MAX_RECONNECT_ATTEMPTS} attempts.
      </p>
    </section>
  );
});
/* eslint-enable max-lines-per-function */
