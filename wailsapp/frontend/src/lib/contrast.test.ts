// Guards every theme's WCAG contrast floors by parsing themes.css
// itself, so a palette tweak that breaks readability fails the suite.
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

type Palette = Record<string, string>;

function parseThemes(css: string): Record<string, Palette> {
  const themes: Record<string, Palette> = {};
  const blockRe = /((?:[^{}]+))\{([^}]+)\}/g;
  for (const m of css.matchAll(blockRe)) {
    const selector = m[1];
    const body = m[2];
    const names = [...selector.matchAll(/\[data-theme='([a-z]+)'\]/g)].map((x) => x[1]);
    if (names.length === 0) continue;
    const tokens: Palette = {};
    for (const t of body.matchAll(/--([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\s*;/g)) {
      tokens[t[1]] = t[2];
    }
    for (const n of names) themes[n] = tokens;
  }
  return themes;
}

const lin = (c: number) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => lin(parseInt(hex.slice(i, i + 2), 16) / 255));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
function ratio(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const css = readFileSync(new URL('../themes.css', import.meta.url), 'utf-8');
const themes = parseThemes(css);

// The floors the frontend notes documents. Text pairs use the WCAG AA
// threshold for normal text (4.5); ink is held far higher; faint meta
// text and washed chips get explicit, deliberate floors.
const floors: Array<[string, string, number]> = [
  ['ink', 'page', 9],
  ['ink', 'card', 9],
  ['ink-soft', 'page', 4.5],
  ['ink-soft', 'card', 4.5],
  ['ink-faint', 'page', 3.6],
  ['accent', 'page', 4.5],
  ['accent', 'card', 4.5],
  ['accent-on', 'accent-fill', 4.5],
  ['accent-deep', 'accent-wash', 4.5],
  ['good', 'page', 4.5],
  ['warn', 'page', 4.5],
  ['danger', 'page', 4.5],
  ['good', 'good-wash', 4],
  ['warn', 'warn-wash', 4],
  ['danger', 'danger-wash', 4],
];

describe('theme palettes', () => {
  it('defines all five themes', () => {
    expect(Object.keys(themes).sort()).toEqual(['forest', 'porcelain', 'sand', 'sapphire', 'walnut']);
  });

  for (const [name, palette] of Object.entries(themes)) {
    describe(name, () => {
      for (const [fg, bg, min] of floors) {
        it(`${fg} on ${bg} is at least ${min}:1`, () => {
          expect(palette[fg], `token --${fg} missing`).toBeDefined();
          expect(palette[bg], `token --${bg} missing`).toBeDefined();
          const r = ratio(palette[fg], palette[bg]);
          expect(r, `${fg} ${palette[fg]} on ${bg} ${palette[bg]} = ${r.toFixed(2)}`).toBeGreaterThanOrEqual(min);
        });
      }
    });
  }
});
