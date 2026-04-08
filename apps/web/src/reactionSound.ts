/** Subtle UI feedback (optional). Best-effort; ignores failures (autoplay policies, etc.). */

function beep(freq: number, durationSec: number, gain = 0.04): void {
  try {
    const ctx = new AudioContext();
    const o = ctx.createOscillator();
    const g = ctx.createGain();
    o.type = 'sine';
    o.frequency.value = freq;
    g.gain.value = gain;
    o.connect(g);
    g.connect(ctx.destination);
    o.start();
    o.stop(ctx.currentTime + durationSec);
    o.onended = () => {
      void ctx.close();
    };
  } catch {
    /* ignore */
  }
}

export function playReactionSound(emoji: string): void {
  if (emoji === '👏') {
    beep(280, 0.06, 0.05);
    window.setTimeout(() => {
      beep(320, 0.05, 0.04);
    }, 70);
    return;
  }
  if (emoji === '👍') {
    beep(520, 0.04, 0.035);
    return;
  }
  beep(440, 0.035, 0.03);
}
