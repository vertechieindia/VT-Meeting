import { useCallback, useEffect, useRef, useState } from 'react';

import { config } from '../config';
import { playReactionSound } from '../reactionSound';

export type FloatingReaction = {
  /** Ephemeral UI id (animation instance). */
  id: string;
  reactionId: string;
  reaction: string;
  userId: string;
  userDisplayName?: string;
  /** Stable horizontal band derived from user id (tile-column proxy until video grid wiring). */
  leftPct: number;
};

type WsState = 'idle' | 'connecting' | 'open' | 'closed' | 'error';

const MAX_VISIBLE = 10;
const PENDING_MAX = 2;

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

/** Stable 20–80% horizontal position from user id (deterministic “near column”). */
function leftPctForUser(userId: string): number {
  let h = 2166136261;
  for (let i = 0; i < userId.length; i++) {
    h ^= userId.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return 20 + (Math.abs(h) % 61);
}

type Pending = { reaction: string; reaction_id: string; client_sent_at_ms: number };

/**
 * WebSocket to Go realtime: sends reaction.send (with reaction_id), receives reaction.received.
 */
export function useRealtimeReactions(sessionId: string, accessToken: string | null, soundEnabled = true) {
  const [wsState, setWsState] = useState<WsState>('idle');
  const [items, setItems] = useState<FloatingReaction[]>([]);
  const wsRef = useRef<WebSocket | null>(null);
  const sessionRef = useRef(sessionId);
  const pendingRef = useRef<Pending[]>([]);
  const localUserIdRef = useRef('');
  const soundEnabledRef = useRef(soundEnabled);

  useEffect(() => {
    soundEnabledRef.current = soundEnabled;
  }, [soundEnabled]);

  useEffect(() => {
    sessionRef.current = sessionId;
  }, [sessionId]);

  useEffect(() => {
    const t = accessToken?.trim();
    localUserIdRef.current = t ? parseJwtSub(t) : '';
  }, [accessToken]);

  const sendPayload = useCallback((ws: WebSocket, sid: string, p: Pending) => {
    ws.send(
      JSON.stringify({
        type: 'reaction.send',
        version: 'v1',
        payload: {
          session_id: sid,
          reaction: p.reaction,
          reaction_id: p.reaction_id,
          client_sent_at_ms: p.client_sent_at_ms,
        },
      }),
    );
  }, []);

  useEffect(() => {
    const token = accessToken?.trim();
    const sid = sessionId.trim();
    if (!token || !sid) {
      setWsState('idle');
      return;
    }

    const u = new URL(config.realtimeWsUrl);
    u.searchParams.set('token', token);
    u.searchParams.set('session_id', sid);

    const ws = new WebSocket(u.toString());
    wsRef.current = ws;
    setWsState('connecting');

    const flushPending = () => {
      const s = sessionRef.current.trim();
      if (!s) return;
      while (pendingRef.current.length > 0) {
        const p = pendingRef.current.shift();
        if (p) {
          sendPayload(ws, s, p);
        }
      }
    };

    ws.onopen = () => {
      setWsState('open');
      flushPending();
    };
    ws.onclose = () => {
      setWsState('closed');
      if (wsRef.current === ws) {
        wsRef.current = null;
      }
    };
    ws.onerror = () => {
      setWsState('error');
    };
    ws.onmessage = (ev: MessageEvent<string>) => {
      let msg: {
        type?: string;
        payload?: {
          reaction?: string;
          reaction_id?: string;
          user_id?: string;
          user_display_name?: string;
        };
      };
      try {
        msg = JSON.parse(ev.data) as typeof msg;
      } catch {
        return;
      }
      if (msg.type !== 'reaction.received' || !msg.payload?.reaction || !msg.payload.reaction_id) {
        return;
      }
      const payload = msg.payload;
      const emoji = payload.reaction as string;
      const uid = payload.user_id ?? '';
      if (soundEnabledRef.current && uid && uid !== localUserIdRef.current) {
        playReactionSound(emoji);
      }
      const id = crypto.randomUUID();
      const leftPct = leftPctForUser(uid);
      setItems((prev) => {
        const row: FloatingReaction = {
          id,
          reactionId: payload.reaction_id!,
          reaction: payload.reaction!,
          userId: uid,
          userDisplayName: payload.user_display_name,
          leftPct,
        };
        const next = [...prev, row];
        return next.length > MAX_VISIBLE ? next.slice(-MAX_VISIBLE) : next;
      });
      window.setTimeout(() => {
        setItems((prev) => prev.filter((r) => r.id !== id));
      }, 3000);
    };

    return () => {
      wsRef.current = null;
      ws.close();
    };
  }, [accessToken, sendPayload, sessionId]);

  const sendReaction = useCallback(
    (reaction: string) => {
      const ws = wsRef.current;
      const sid = sessionRef.current.trim();
      if (!sid) {
        return;
      }
      const reaction_id = crypto.randomUUID();
      const client_sent_at_ms = Date.now();
      const p: Pending = { reaction, reaction_id, client_sent_at_ms };
      if (!ws || ws.readyState !== WebSocket.OPEN) {
        if (pendingRef.current.length < PENDING_MAX) {
          pendingRef.current.push(p);
        }
        return;
      }
      sendPayload(ws, sid, p);
    },
    [sendPayload],
  );

  return { sendReaction, items, wsState };
}
