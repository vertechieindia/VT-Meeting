import { Room } from 'livekit-client';
import { useCallback, useEffect, useState } from 'react';

type Props = {
  room: Room | null;
  onLeave: () => void;
  onToggleCamera: () => void;
  cameraDisabled: boolean;
};

export function Controls({ room, onLeave, onToggleCamera, cameraDisabled }: Props) {
  const [, setTick] = useState(0);
  const bump = useCallback(() => {
    setTick((t) => t + 1);
  }, []);

  useEffect(() => {
    if (!room) return;
    const lp = room.localParticipant;
    const onMute = () => {
      bump();
    };
    lp.on('trackMuted', onMute);
    lp.on('trackUnmuted', onMute);
    return () => {
      lp.off('trackMuted', onMute);
      lp.off('trackUnmuted', onMute);
    };
  }, [room, bump]);

  const micOn = room?.localParticipant.isMicrophoneEnabled ?? false;
  const camOn = room?.localParticipant.isCameraEnabled ?? false;

  const toggleMic = () => {
    if (!room) return;
    const next = !room.localParticipant.isMicrophoneEnabled;
    void room.localParticipant.setMicrophoneEnabled(next);
    bump();
  };

  return (
    <div className="flex shrink-0 items-center justify-center gap-2 border-t border-slate-800/80 bg-slate-950/95 px-4 py-3 backdrop-blur">
      <button
        type="button"
        onClick={toggleMic}
        disabled={!room}
        title={micOn ? 'Mute microphone' : 'Unmute microphone'}
        className={`flex h-12 w-12 items-center justify-center rounded-full text-lg transition ${
          micOn
            ? 'bg-slate-700 text-white hover:bg-slate-600'
            : 'bg-amber-600 text-white hover:bg-amber-500'
        } disabled:opacity-40`}
      >
        {micOn ? '🎤' : '🔇'}
      </button>
      <button
        type="button"
        onClick={onToggleCamera}
        disabled={!room || cameraDisabled}
        title={camOn ? 'Turn camera off' : 'Turn camera on'}
        className={`flex h-12 w-12 items-center justify-center rounded-full text-lg transition ${
          camOn
            ? 'bg-slate-700 text-white hover:bg-slate-600'
            : 'bg-amber-600 text-white hover:bg-amber-500'
        } disabled:opacity-40`}
      >
        {camOn ? '📷' : '📵'}
      </button>
      <button
        type="button"
        onClick={onLeave}
        className="ml-2 rounded-full bg-red-600 px-5 py-2.5 text-sm font-semibold text-white shadow-lg shadow-red-900/30 transition hover:bg-red-500"
      >
        Leave
      </button>
    </div>
  );
}
