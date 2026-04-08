import {
  LocalParticipant,
  RemoteParticipant,
  Room,
  RoomEvent,
  Track,
  type TrackPublication,
} from 'livekit-client';
import { useEffect, useRef, useState } from 'react';

type TileProps = {
  participant: LocalParticipant | RemoteParticipant;
  local: boolean;
};

function ParticipantTile({ participant, local }: TileProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [pubEpoch, setPubEpoch] = useState(0);

  useEffect(() => {
    const bump = () => {
      setPubEpoch((v) => v + 1);
    };
    participant.on('trackPublished', bump);
    participant.on('trackUnpublished', bump);
    participant.on('trackMuted', bump);
    participant.on('trackUnmuted', bump);
    return () => {
      participant.off('trackPublished', bump);
      participant.off('trackUnpublished', bump);
      participant.off('trackMuted', bump);
      participant.off('trackUnmuted', bump);
    };
  }, [participant]);

  useEffect(() => {
    const el = videoRef.current;
    if (!el) return;
    const pubs: TrackPublication[] = [...participant.videoTrackPublications.values()];
    const pub =
      participant.getTrackPublication(Track.Source.Camera) ?? pubs[0];
    const track = pub?.track;
    if (track && 'attach' in track) {
      track.attach(el);
      return () => {
        track.detach(el);
      };
    }
    return undefined;
  }, [participant, pubEpoch]);

  const label = participant.name || participant.identity;

  return (
    <div
      className={`relative flex aspect-video w-full overflow-hidden rounded-xl border-2 bg-slate-900 ${
        local ? 'border-indigo-500 ring-1 ring-indigo-500/40' : 'border-slate-700'
      }`}
    >
      <video
        ref={videoRef}
        className="h-full w-full object-cover"
        playsInline
        muted={local}
        autoPlay
      />
      <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/70 to-transparent px-2 py-2">
        <span className="text-xs font-medium text-white">
          {label}
          {local ? ' (You)' : ''}
        </span>
      </div>
    </div>
  );
}

type Props = {
  room: Room | null;
};

export function VideoGrid({ room }: Props) {
  const [, setGridEpoch] = useState(0);
  const bump = () => {
    setGridEpoch((x) => x + 1);
  };

  useEffect(() => {
    if (!room) return;
    const onChange = () => {
      bump();
    };
    room.on(RoomEvent.ParticipantConnected, onChange);
    room.on(RoomEvent.ParticipantDisconnected, onChange);
    room.on(RoomEvent.ActiveSpeakersChanged, onChange);
    return () => {
      room.off(RoomEvent.ParticipantConnected, onChange);
      room.off(RoomEvent.ParticipantDisconnected, onChange);
      room.off(RoomEvent.ActiveSpeakersChanged, onChange);
    };
  }, [room]);

  if (!room) {
    return (
      <div className="flex flex-1 items-center justify-center rounded-xl border border-dashed border-slate-700 bg-slate-900/50 p-12 text-center text-slate-500">
        <p className="text-sm">Connecting media…</p>
      </div>
    );
  }

  const locals = [room.localParticipant];
  const remotes = Array.from(room.remoteParticipants.values());
  const total = locals.length + remotes.length;
  const gridClass =
    total <= 1
      ? 'grid max-w-5xl grid-cols-1 mx-auto'
      : total <= 4
        ? 'grid grid-cols-1 gap-3 sm:grid-cols-2 md:max-w-6xl md:mx-auto'
        : 'grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 md:max-w-7xl md:mx-auto';

  return (
    <div className={`flex-1 overflow-auto p-3 md:p-4 ${gridClass}`}>
      {locals.map((p) => (
        <ParticipantTile key={p.identity} participant={p} local />
      ))}
      {remotes.map((p) => (
        <ParticipantTile key={p.identity} participant={p} local={false} />
      ))}
    </div>
  );
}
