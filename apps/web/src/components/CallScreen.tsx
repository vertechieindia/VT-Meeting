import type { Room } from 'livekit-client';
import { useCallback, useEffect, useRef, useState } from 'react';

import { useRealtimeReactions } from '../hooks/useRealtimeReactions';
import { CallLayout } from './Layout/CallLayout';
import { Controls } from './Controls/Controls';
import { Header } from './Header/Header';
import { MediaCall, type MediaCallHandle, type UIState } from './MediaCall';
import { Reactions } from './Reactions';
import { VideoGrid } from './VideoGrid/VideoGrid';

type Props = {
  sessionId: string;
  accessToken: string;
  onLeave: () => void;
};

export function CallScreen({ sessionId, accessToken, onLeave }: Props) {
  const mediaRef = useRef<MediaCallHandle>(null);
  const [lkRoom, setLkRoom] = useState<Room | null>(null);
  const [mediaUi, setMediaUi] = useState<UIState>('idle');
  const [mediaError, setMediaError] = useState<string | null>(null);
  const [connectedAt, setConnectedAt] = useState<number | null>(null);
  const [elapsedSec, setElapsedSec] = useState(0);

  const { sendReaction, items, wsState } = useRealtimeReactions(sessionId, accessToken);

  const onMediaStateChange = useCallback((s: UIState, err: string | null) => {
    setMediaUi(s);
    setMediaError(err);
    if (s === 'connected') {
      setConnectedAt((t) => t ?? Date.now());
    }
    if (s === 'disconnected' || s === 'error' || s === 'idle') {
      setConnectedAt(null);
      setElapsedSec(0);
    }
  }, []);

  useEffect(() => {
    if (connectedAt == null) {
      return;
    }
    const tick = () => {
      setElapsedSec(Math.max(0, Math.floor((Date.now() - connectedAt) / 1000)));
    };
    tick();
    const id = window.setInterval(tick, 1000);
    return () => window.clearInterval(id);
  }, [connectedAt]);

  const handleLeave = useCallback(() => {
    mediaRef.current?.disconnect();
    setLkRoom(null);
    onLeave();
  }, [onLeave]);

  const fullScreenSpinner = mediaUi === 'fetching_token' || mediaUi === 'connecting';

  return (
    <CallLayout>
      <MediaCall
        ref={mediaRef}
        sessionId={sessionId}
        accessToken={accessToken}
        autoConnect
        compact
        onRoomChange={setLkRoom}
        onMediaStateChange={onMediaStateChange}
      />

      <Header sessionName={sessionId} callDurationSec={connectedAt != null ? elapsedSec : null} />

      {mediaUi === 'reconnecting' && (
        <div className="border-b border-amber-900/50 bg-amber-950/40 px-4 py-2 text-center text-sm text-amber-100">
          Reconnecting…
        </div>
      )}

      {mediaError && (
        <div className="border-b border-red-900/50 bg-red-950/40 px-4 py-2 text-center text-sm text-red-100" role="alert">
          {mediaError}
        </div>
      )}

      <div className="relative flex min-h-0 flex-1 flex-col">
        <VideoGrid room={lkRoom} />

        <div className="pointer-events-none absolute inset-0 flex flex-col justify-end pb-24">
          <div className="pointer-events-auto px-4">
            <Reactions sendReaction={sendReaction} items={items} wsState={wsState} />
          </div>
        </div>

        {fullScreenSpinner && (
          <div className="absolute inset-0 z-10 flex flex-col items-center justify-center gap-3 bg-slate-950/75 backdrop-blur-sm">
            <div
              className="h-10 w-10 animate-spin rounded-full border-2 border-indigo-400 border-t-transparent"
              aria-hidden
            />
            <p className="text-sm text-slate-300">
              {mediaUi === 'fetching_token' ? 'Preparing session…' : 'Connecting to room…'}
            </p>
          </div>
        )}
      </div>

      <Controls
        room={lkRoom}
        onLeave={handleLeave}
        onToggleCamera={() => mediaRef.current?.toggleCamera()}
        cameraDisabled={mediaUi !== 'connected' && mediaUi !== 'reconnecting'}
      />
    </CallLayout>
  );
}
