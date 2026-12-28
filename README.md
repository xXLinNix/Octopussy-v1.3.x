[google75a596e86407c27e.html](https://github.com/user-attachments/files/36947009/google75a596e86407c27e.html)
# Octopussy

Octopussy is a local server emulator for **007 First Light**: it runs the game's online services on your own PC, so TacSim, progression, challenges and inventory work offline.

I've forked off from the original work that was done ([thepeacockproject/Octopussy](https://github.com/thepeacockproject/Octopussy)). We got Octopussy running a local server and having First Light connect to it successfully. Pre-existing saves can be seeded into the local database — tested with a full offline playthrough save, where challenges and missions carried over to the new online profile.

## Supported game versions

| Game version | Status |
|---|---|
| **1.4.0** | Tested and working |
| 1.3.2 | Tested and working |
| 1.3.0 | Tested and working |

## New launcher

- **Home:** play, start or stop the server, and see your rank, XP, Intel and progress
- **Game:** find your game install, patch the exe or undo the patch, or play without Octopussy
- **Profiles:** back up, restore or reset your progress. A backup is made before every restore or reset.
- **Logs:** watch the server log and copy diagnostics for bug reports
- **Settings:** start with Windows, tray icon, light or dark theme, finished-campaign seeding, update check and more

<img width="2212" height="1546" alt="image" src="https://github.com/user-attachments/assets/254d3e42-eb2c-4f0f-876a-6a50d36423d7" />


## Features

- **Local backend** — `Octopussy.exe` listens on `127.0.0.1:80` and answers the game's online services: login/Init, menu content, hub, sessions, progression, challenges, inventory/unlockables, leaderboards and custom profile data.
- **TacSim missions** — start and finish escalations, operations and activities. Completing an escalation tier unlocks the next one, and the full group completes when every tier is done.
- **Saved progression** — XP, Intel, rank, mission completions, escalation tiers and mission-list unlocks persist in `octopussy.db`.
- **Blob store** — card art, UI images and menu page data served from the local server (bundled with the installer).
- **Launcher** — `007Launcher.exe` opens a window to start and stop the server, play, view profiles, back up or reset progress, read logs and change settings. The game is patched in memory; the exe on disk is left untouched unless you choose to patch it.
- **Save seeding** — optionally seed a fresh profile from a finished offline campaign save (story challenges and unlockables).
- **Baseline loadout** — every profile owns the Q-Watch, the default gadget slots and the service pistol from the start.

## Install

1. Download the latest installer from [Releases](../../releases).
2. Run `Octopussy-Setup-<version>.exe`.
   - The game is detected automatically (Steam, Epic or repack installs); otherwise point the installer at `007FirstLight.exe`.
   - Leave **Install the online blob store** checked so menus, cards and store art render.
   - Optional: start the server with Windows, seed new profiles with a finished campaign, patch the game exe on disk.
3. Open **Octopussy Launcher** and press **Play**. The server starts by itself if it isn't already running. The **007 First Light (Octopussy)** shortcut does the same without opening the window.

After a server restart, restart the game as well, or turn on **Survive server restarts** in the launcher's settings.

## Known limitations

- Game content (missions, challenges, unlockables) is from the 1.3.x data capture, so content added in 1.4 may be missing.
- Leaderboards are static (no real online players).
- `CompleteCachedChallenges` is not implemented yet.

## Building from source

Requires Go 1.27+.

```bash
go test ./...
go build -o Octopussy.exe .
go build -ldflags "-H=windowsgui" -o 007Launcher.exe ./cmd/007launcher
```

The Windows installer is built with `installer\build-installer.cmd` (needs Go and Inno Setup 6/7); see `installer\README.txt` for details.

## Credits

- Original Octopussy work: [thepeacockproject](https://github.com/thepeacockproject/Octopussy)
- Launcher and patching approach inspired by [Peacock](https://github.com/thepeacockproject/Peacock)

## License

All source code in this repository is under the GNU Affero General Public License, v3.0. See [LICENSE](LICENSE) for a full copy.


## Support

Octopussy is free and will stay free. If you'd like to support development, you can:

- [Ko-fi — ko-fi.com/xxlinnix](https://ko-fi.com/xxlinnix)

Donations are optional and go toward the server and launcher work — they don't unlock anything.
google-site-verification: google75a596e86407c27e.html
