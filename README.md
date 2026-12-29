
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
- **TacSim missions** — start and finish escalations, operations and activities, including the 1.4 **Double or Die** arenas mode. Completing an escalation tier unlocks the next one, and the full group completes when every tier is done.
- **1.4 DLC content** — Double or Die (Arenas) and its challenges, the Shutdown escalation, The escape and Clean infiltration+ operations (see [Game content](#game-content)).
- **1.4 unlockables** — G2 Glasses, the three Missile Pen upgrades, K&S Burst Pistol, Zukovsky-95 AR, Gilded SMG, Hoarfrost, The Wraith, Forest Operative, Crimson Soirée, Fit for a King and Crewman's Outfit, with the Missile Pen gadget slots.
- **Saved progression** — XP, Intel, rank, mission completions, escalation tiers and mission-list unlocks persist in `octopussy.db`.
- **Blob store** — card art, UI images and menu page data served from the local server (bundled with the installer).
- **Launcher** — `007Launcher.exe` opens a window to start and stop the server, play, manage switchable save profiles (create, duplicate, rename, delete and switch), back up or reset progress, read logs and change settings. The game is patched in memory; the exe on disk is left untouched unless you choose to patch it.
- **Save seeding** — optionally seed a fresh profile from a finished offline campaign save (story challenges and unlockables).
- **Baseline loadout** — every profile owns the Q-Watch, the default gadget slots, the service pistol, the G2 Glasses and the four 1.4 promotional items (Hoarfrost, The Wraith, Fit for a King, Crewman's Outfit) from the start.

## Game content

Missions, challenges and unlockables are served from the data in `data\`:

- **Base content** — the campaign, Operations, Activities and Escalations (including The Workshop and Extraction Avenues).
- **Double or Die** (You Only Live Once DLC, 1.4) — the TacSim Arenas mode: the **Double or Die** button in the TacSim hub, its briefing, the arena run itself, and its 22 challenges (First / Third / Seventh arena, Didn't die, Infiltration / Brawler / Bluff / Marksman / Silent takedowns / Speed runner 1–3).
- **Shutdown** — a three-tier Escalation (MI6 Operations).
- **The escape** — an Operation (Aleph, Mauritania).
- **Clean infiltration+** — an Operation (Slovakia laundry).
- **The exhibition** — a three-tier Escalation. This is unfinished content in the game data: the level loads, but its combat setup is not in the game files, so the enemies cannot be engaged.
- **1.4 unlockables** — G2 Glasses; Missile Pen upgrades (Radius Increase, Burst Missile, Electric Missile); K&S Burst Pistol; Zukovsky-95 AR; Gilded SMG; Hoarfrost; The Wraith; Forest Operative; Crimson Soirée; Fit for a King; Crewman's Outfit; and the Missile Pen gadget slots. G2 Glasses and the four promotional items are granted to every profile because their real sources (Twitch drops, a HITMAN mission and friend invites) are not available on this server.

## Install

1. Download the latest installer from [Releases](../../releases).
2. Run `Octopussy-Setup-<version>.exe`.
   - The game is detected automatically (Steam, Epic or repack installs); otherwise point the installer at `007FirstLight.exe`.
   - Leave **Install the online blob store** checked so menus, cards and store art render.
   - Optional: start the server with Windows, seed new profiles with a finished campaign, patch the game exe on disk.
3. Open **Octopussy Launcher** and press **Play**. The server starts by itself if it isn't already running. The **007 First Light (Octopussy)** shortcut does the same without opening the window.

After a server restart, restart the game as well, or turn on **Survive server restarts** in the launcher's settings.

## Known limitations

- **The exhibition** loads the Kensington museum but cannot be played as a fight (unfinished content in the game data).
- **Clean infiltration+** card title shows as `[CLEAN INFILTRATION+]` — its loc resource isn't loaded by the 1.4 client.
- **"How you dune?"** activity is not added (no checkpoint found in the game files).
- Art for the added missions reuses existing images where the 1.4 art has no recoverable path.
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

