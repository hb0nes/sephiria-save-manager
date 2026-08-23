// Pure formatting helpers. Anything the backend already formats
// (play time, copy strings) arrives formatted; these cover the
// presentation-only leftovers.

export function relativeTime(unixMs: number, now = Date.now()): string {
  const s = Math.max(0, Math.floor((now - unixMs) / 1000));
  if (s < 10) return 'just now';
  if (s < 60) return `${s} s ago`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} h ago`;
  const d = Math.floor(h / 24);
  if (d === 1) return 'yesterday';
  if (d < 7) return `${d} days ago`;
  return new Date(unixMs).toLocaleDateString();
}

export function clockTime(unixMs: number): string {
  return new Date(unixMs).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  });
}

export function dayLabel(unixMs: number, now = Date.now()): string {
  const d = new Date(unixMs);
  const today = new Date(now);
  const sameDay = d.toDateString() === today.toDateString();
  if (sameDay) return 'today';
  const yesterday = new Date(now - 86400000);
  if (d.toDateString() === yesterday.toDateString()) return 'yesterday';
  return d.toLocaleDateString([], { month: 'short', day: 'numeric' });
}

// One short line for a timeline card: relative wording today, the day
// otherwise. Never two labels that repeat each other.
export function whenLabel(unixMs: number, now = Date.now()): string {
  const day = dayLabel(unixMs, now);
  return day === 'today' ? relativeTime(unixMs, now) : day;
}

// Stage identifiers arrive as "Rabbittown_Chapter3"; read them as words.
export function prettyStage(s: string): string {
  return s.replaceAll('_', ' ');
}

export function formatBytes(b: number): string {
  const kb = 1024;
  const mb = kb * 1024;
  const gb = mb * 1024;
  if (b >= gb) return `${(b / gb).toFixed(1)} GB`;
  if (b >= mb) return `${(b / mb).toFixed(1)} MB`;
  if (b >= kb) return `${(b / kb).toFixed(1)} KB`;
  return `${b} B`;
}

// Uppercase hex of the unsigned 32-bit seed pattern, the way players
// share seeds. Mirrors the Go side's seedHex.
export function seedHexOf(seed: number): string {
  return (seed >>> 0).toString(16).toUpperCase().padStart(8, '0');
}

export function formatGold(n: number): string {
  return n.toLocaleString('en-US');
}

export function formatHP(hp: number): string {
  return Number.isInteger(hp) ? String(hp) : hp.toFixed(1);
}

// Trigger badges: how a snapshot came to exist, at a glance.
export function triggerLabel(trigger: string): string {
  switch (trigger) {
    case 'hotkey':
      return 'hotkey';
    case 'manual':
      return 'manual';
    case 'pre-restore':
      return 'auto · pre-restore';
    case 'pre-edit':
      return 'auto · pre-edit';
    default:
      return trigger;
  }
}

export function isAutoTrigger(trigger: string): boolean {
  return trigger === 'pre-restore' || trigger === 'pre-edit';
}

// Maps a KeyboardEvent to the backend's canonical binding string
// ("Ctrl+Shift+F9"), or null when the pressed key cannot anchor a binding.
export function bindingFromEvent(e: KeyboardEvent): string | null {
  const key = canonicalKey(e.key);
  if (!key) return null;
  const parts: string[] = [];
  if (e.ctrlKey) parts.push('Ctrl');
  if (e.altKey) parts.push('Alt');
  if (e.shiftKey) parts.push('Shift');
  if (e.metaKey) parts.push('Win');
  parts.push(key);
  return parts.join('+');
}

function canonicalKey(k: string): string | null {
  if (/^F([1-9]|1[0-9]|20)$/.test(k)) return k;
  if (/^[a-zA-Z]$/.test(k)) return k.toUpperCase();
  if (/^[0-9]$/.test(k)) return k;
  switch (k) {
    case ' ':
      return 'Space';
    case 'Enter':
      return 'Enter';
    case 'Tab':
      return 'Tab';
    case 'Delete':
      return 'Delete';
    case 'ArrowUp':
      return 'Up';
    case 'ArrowDown':
      return 'Down';
    case 'ArrowLeft':
      return 'Left';
    case 'ArrowRight':
      return 'Right';
    default:
      return null;
  }
}
