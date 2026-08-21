import { describe, expect, it } from 'vitest';
import {
  bindingFromEvent,
  formatBytes,
  prettyStage,
  relativeTime,
  seedHexOf,
  triggerLabel,
  whenLabel,
} from './format';

describe('relativeTime', () => {
  const now = 1_755_000_000_000;
  it('names the near past', () => {
    expect(relativeTime(now - 5_000, now)).toBe('just now');
    expect(relativeTime(now - 42_000, now)).toBe('42 s ago');
    expect(relativeTime(now - 3 * 60_000, now)).toBe('3 min ago');
    expect(relativeTime(now - 2 * 3_600_000, now)).toBe('2 h ago');
  });
  it('never goes negative for clock skew', () => {
    expect(relativeTime(now + 60_000, now)).toBe('just now');
  });
});

describe('whenLabel', () => {
  it('is relative today and a day name otherwise', () => {
    const now = new Date(2026, 7, 21, 14, 0, 0).getTime();
    expect(whenLabel(now - 3 * 60_000, now)).toBe('3 min ago');
    expect(whenLabel(now - 26 * 3_600_000, now)).toBe('yesterday');
  });
});

describe('prettyStage', () => {
  it('reads identifiers as words', () => {
    expect(prettyStage('Rabbittown_Chapter3')).toBe('Rabbittown Chapter3');
    expect(prettyStage('Moleland')).toBe('Moleland');
  });
});

describe('seedHexOf', () => {
  it('matches the Go side for negative seeds', () => {
    expect(seedHexOf(-211524131)).toBe('F36465DD');
  });
  it('pads small seeds', () => {
    expect(seedHexOf(1)).toBe('00000001');
  });
});

describe('formatBytes', () => {
  it('scales with one decimal', () => {
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(2_202_009)).toBe('2.1 MB');
  });
});

describe('bindingFromEvent', () => {
  const ev = (key: string, mods: Partial<KeyboardEvent> = {}) =>
    ({ key, ctrlKey: false, altKey: false, shiftKey: false, metaKey: false, ...mods }) as KeyboardEvent;

  it('builds canonical strings the Go parser accepts', () => {
    expect(bindingFromEvent(ev('F5', { ctrlKey: true }))).toBe('Ctrl+F5');
    expect(bindingFromEvent(ev('a', { ctrlKey: true, shiftKey: true }))).toBe('Ctrl+Shift+A');
    expect(bindingFromEvent(ev(' ', { altKey: true }))).toBe('Alt+Space');
    expect(bindingFromEvent(ev('ArrowUp', { ctrlKey: true }))).toBe('Ctrl+Up');
  });

  it('rejects bare modifiers and unknown keys', () => {
    expect(bindingFromEvent(ev('Control', { ctrlKey: true }))).toBeNull();
    expect(bindingFromEvent(ev('F21'))).toBeNull();
    expect(bindingFromEvent(ev('!'))).toBeNull();
  });
});

describe('triggerLabel', () => {
  it('marks automatic snapshots so they read as automatic', () => {
    expect(triggerLabel('pre-restore')).toBe('auto · pre-restore');
    expect(triggerLabel('pre-edit')).toBe('auto · pre-edit');
    expect(triggerLabel('hotkey')).toBe('hotkey');
  });
});
