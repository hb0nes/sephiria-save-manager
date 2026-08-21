# Extracts the item catalog and icon sprites from the installed game
# (read only), caching them as front end build assets:
#
#   wailsapp/frontend/public/items/{entityID}.png
#   wailsapp/frontend/src/lib/generated/items.json
#
# The chain, verified against game build 1.0.29:
#   item definition assets are MonoBehaviours named "{entityID}_{Symbol}"
#   holding the id, the localization keys Item_{Symbol}_Name /
#   _FlavorText, and a PPtr to the icon sprite in the same file;
#   display names come from StreamingAssets\Localization\en-US.json.
#
# Run: uv run extract.py        (rerun after a game update)
import json
import re
import struct
import sys
from pathlib import Path

import UnityPy

# Game root: first argument, else the default Steam location.
DEFAULT_GAME = r"C:\Program Files (x86)\Steam\steamapps\common\Sephiria"
GAME = Path(sys.argv[1] if len(sys.argv) > 1 else DEFAULT_GAME)
DATA = GAME / "Sephiria_Data"
REPO = Path(__file__).resolve().parents[2]
OUT_ICONS = REPO / "wailsapp" / "frontend" / "public" / "items"
OUT_JSON = REPO / "wailsapp" / "frontend" / "src" / "lib" / "generated" / "items.json"

NAME_RE = re.compile(r"^(\d+)_(\S+)$")


def read_aligned_string(data: bytes, pos: int) -> tuple[str, int]:
    (n,) = struct.unpack_from("<i", data, pos)
    if n < 0 or n > 10_000:
        raise ValueError(f"bad string length {n}")
    s = data[pos + 4 : pos + 4 + n].decode("utf-8")
    pos += 4 + n
    pos += (4 - pos % 4) % 4
    return s, pos


def parse_item_def(data: bytes) -> dict | None:
    # Layout: GameObject PPtr (12), m_Enabled (4), m_Script PPtr (12),
    # m_Name, activeType (4), id (4), aName key, aFlavorText key,
    # categories (count + strings), cost (4), customCost (4), rarity (4),
    # icon PPtr (4 + 8). Every step is verified; a surprise returns None
    # rather than a wrong row.
    try:
        pos = 28
        name, pos = read_aligned_string(data, pos)
        m = NAME_RE.match(name)
        if not m:
            return None
        pos += 4  # activeType
        (item_id,) = struct.unpack_from("<i", data, pos)
        pos += 4
        if item_id != int(m.group(1)):
            return None
        name_key, pos = read_aligned_string(data, pos)
        # Most defs use Item_{Symbol}_Name, but tablets carry a
        # StoneTablet_ prefix and magic charms point at Skill_{nnnn}_Name.
        if not re.fullmatch(r"(Item|Skill)_[A-Za-z0-9_]+_Name", name_key):
            return None
        _flavor, pos = read_aligned_string(data, pos)
        (ncat,) = struct.unpack_from("<i", data, pos)
        pos += 4
        if ncat < 0 or ncat > 32:
            return None
        cats = []
        for _ in range(ncat):
            c, pos = read_aligned_string(data, pos)
            cats.append(c)
        pos += 8  # cost, customCost
        (rarity,) = struct.unpack_from("<i", data, pos)
        pos += 4
        icon_file, icon_path = struct.unpack_from("<iq", data, pos)
        return {
            "id": item_id,
            "symbol": m.group(2),
            "nameKey": name_key,
            "categories": cats,
            "rarity": rarity,
            "iconFile": icon_file,
            "iconPath": icon_path,
        }
    except (ValueError, struct.error, UnicodeDecodeError):
        return None


def main() -> int:
    loc = json.loads((DATA / "StreamingAssets" / "Localization" / "en-US.json").read_text("utf-8"))

    # Load every candidate serialized file once; icon PPtrs cross files
    # via each file's externals table.
    file_names = [
        "globalgamemanagers.assets",
        "sharedassets0.assets",
        "sharedassets1.assets",
        "sharedassets2.assets",
        "resources.assets",
        "level0",
        "level1",
        "level2",
    ]
    files = {}
    for fname in file_names:
        env = UnityPy.load(str(DATA / fname))
        files[fname] = (env.assets[0], (DATA / fname).read_bytes())

    def resolve_sprite(src_name, icon_file, icon_path):
        sf, _ = files[src_name]
        if icon_file == 0:
            target_sf = sf
        else:
            ext = sf.externals[icon_file - 1].path
            base = ext.replace("\\", "/").rsplit("/", 1)[-1]
            if base not in files:
                return None, f"external {ext} not loaded"
            target_sf = files[base][0]
        target = target_sf.objects.get(icon_path)
        if target is None or target.type.name != "Sprite":
            return None, f"path {icon_path} is not a sprite in target"
        return target, ""

    items = {}
    icon_missing = []
    for fname, (sf, raw) in files.items():
        for obj in sf.objects.values():
            if obj.type.name != "MonoBehaviour":
                continue
            data = raw[obj.byte_start : obj.byte_start + obj.byte_size]
            item = parse_item_def(data)
            if item is None:
                continue
            if item["id"] in items:
                continue
            name = loc.get(item["nameKey"], item["symbol"].replace("_", " "))
            entry = {
                "name": name,
                "symbol": item["symbol"],
                "rarity": item["rarity"],
                "categories": item["categories"],
            }
            icon_saved = False
            if item["iconPath"] > 0:
                target, why = resolve_sprite(fname, item["iconFile"], item["iconPath"])
                if target is not None:
                    try:
                        img = target.read().image
                        OUT_ICONS.mkdir(parents=True, exist_ok=True)
                        img.save(OUT_ICONS / f"{item['id']}.png")
                        icon_saved = True
                    except Exception as e:
                        icon_missing.append((item["id"], name, f"decode: {e}"))
                else:
                    icon_missing.append((item["id"], name, why))
            else:
                icon_missing.append((item["id"], name, "no icon reference"))
            entry["icon"] = icon_saved
            items[item["id"]] = entry

    OUT_JSON.parent.mkdir(parents=True, exist_ok=True)
    ordered = {str(k): items[k] for k in sorted(items)}
    OUT_JSON.write_text(json.dumps(ordered, indent=1, ensure_ascii=False) + "\n", "utf-8")

    with_icons = sum(1 for v in items.values() if v["icon"])
    print(f"items: {len(items)}, with icons: {with_icons}")
    if icon_missing:
        print(f"no icon for {len(icon_missing)}:")
        for iid, name, why in icon_missing[:15]:
            print(f"  {iid} {name}: {why}")

    # Coverage check against ids seen in the real save fixtures.
    fixture_ids = [2058, 1032, 1151, 1009, 2053, 1304, 1289, 2027, 1067, 1185, 1213, 3002, 3018, 1088]
    missing = [i for i in fixture_ids if i not in items]
    print(f"fixture inventory ids covered: {len(fixture_ids) - len(missing)}/{len(fixture_ids)}")
    if missing:
        print("  missing:", missing)
    return 0


if __name__ == "__main__":
    sys.exit(main())
