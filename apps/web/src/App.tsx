import { useState } from 'react';

import { CallScreen } from './components/CallScreen';
import { JoinScreen } from './components/JoinScreen/JoinScreen';

type Phase = 'join' | 'call';

export function App() {
  const [phase, setPhase] = useState<Phase>('join');
  const [sessionId, setSessionId] = useState('');
  const [accessToken, setAccessToken] = useState('');

  if (phase === 'join') {
    return (
      <JoinScreen
        onJoin={(sid, token) => {
          setSessionId(sid);
          setAccessToken(token);
          setPhase('call');
        }}
      />
    );
  }

  return (
    <CallScreen
      sessionId={sessionId}
      accessToken={accessToken}
      onLeave={() => {
        setPhase('join');
      }}
    />
  );
}
