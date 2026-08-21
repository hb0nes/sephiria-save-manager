// Build-time extraction of weapon names from the installed game's plain
// JSON localization (read only). Output is cached in the repo at
// src/lib/generated/weapons.json so the app never reads the game install
// at runtime. Rerun after a game update: npm run extract:weapons
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
// Game root: first argument, else the default Steam location.
const gameRoot =
  process.argv[2] ?? 'C:/Program Files (x86)/Steam/steamapps/common/Sephiria';
const src = resolve(gameRoot, 'Sephiria_Data/StreamingAssets/Localization/en-US.json');
const out = resolve(here, '../src/lib/generated/weapons.json');

const data = JSON.parse(readFileSync(src, 'utf8'));
const weapons = {};
for (const [key, value] of Object.entries(data)) {
  const m = /^Weapon_(\d+)_Name$/.exec(key);
  if (m) weapons[String(parseInt(m[1], 10))] = value;
}

mkdirSync(dirname(out), { recursive: true });
writeFileSync(out, JSON.stringify(weapons, null, 2) + '\n');
console.log(`wrote ${Object.keys(weapons).length} weapon names to ${out}`);
