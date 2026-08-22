# Sephiria Save Manager

Snapshot and restore [Sephiria](https://store.steampowered.com/) saves with a global
hotkey, plus an editor for the live save. Windows only. Unofficial fan tool, not
affiliated with the developers.

## Run

Start `SephiriaSaveManager-wails.exe`. It sits in the tray and needs the WebView2
runtime, which ships with Windows 11.

| Hotkey | Action |
| --- | --- |
| `Ctrl+F5` | Snapshot |
| `Ctrl+F9` | Restore latest |
| `Ctrl+F10` | Undo the last restore |
| `Ctrl+F11` | Show the window |

Restoring works while the game runs: quit to the main menu, restore, then load the save.
Editing does not, because the game overwrites edits at its next autosave. Snapshots are
stored in `%LOCALAPPDATA%\SephiriaSaveManager\`, never beside your saves.

## Build

Needs Go, Node, [Wails](https://wails.io) v2 and a C toolchain.

```
set PATH=C:\msys64\ucrt64\bin;%PATH%
set CGO_ENABLED=1
cd wailsapp
wails build
```

The binary lands in `wailsapp/build/bin/`.

## Item names and icons

No game assets are shipped here, so the inventory editor shows raw entity ids until you
import them from your own installation, read only. First run walks you through it; Settings
has an Import/Re-import button for later, including after a game update.
