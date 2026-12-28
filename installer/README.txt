Octopussy Server for 007 First Light
====================================

What this installs
  Octopussy.exe       local backend for 007 First Light (listens on 127.0.0.1:80)
  007Launcher.exe     the launcher: runs the server, starts the game, and manages
                      profiles, backups, settings and logs
  gamepath.txt        path to 007FirstLight.exe used by the launcher
  blobs\              the game's online blob store (escalation and store art,
  blobdiff.json       UI images, menu page data) that the game downloads from
                      the server; without it menus show blank art and empty
                      settings/journal pages. 320 MB, installed by default.
  hosts entries       OPTIONAL (unchecked by default): kconf.ioi-cloud.com,
                      knt.online, pc-prod.knt.online, kauth-dev.ioi-cloud.com
                      -> 127.0.0.1, inside a marked # BEGIN/END Octopussy block.

  Supported game installs
    Steam, Epic and repack installs are all detected automatically (Steam
    library folders and Epic manifests are searched); if detection fails,
    pick 007FirstLight.exe on the "Game installation" page. The game files
    themselves are not modified except by the optional exe patch.

  Why the hosts entries are optional
    The launcher already rewrites the game's config hostname in memory or on
    disk (kconf.ioi-cloud.com -> 127.0.0.1), so the game finds the local server
    without touching Windows' hosts file. The hosts block does the same
    redirect at the DNS level and is only a fallback for requests the patch
    does not rewrite: starting the game without the launcher, or a different
    game build that uses another hostname. Without it the game still works
    through the launcher; an unpatched start could try to reach the real IOI
    servers instead. Editing the hosts file needs administrator rights; the
    installer backs it up to hosts.octopussy.bak and removes the block on
    uninstall. You can add it later by running the installer again and ticking
    the box.

How to play
  1. Open "Octopussy Launcher" (Desktop or Start Menu) and press Play. It starts
     the server if needed and patches the game in memory. The first run creates
     octopussy.db and logs\ in this folder.
  2. The "007 First Light (Octopussy)" shortcut does the same without opening
     the launcher window.
  3. Closing the launcher leaves the server running. Stop it on the Home page.
  4. If you patched the game exe during setup, you can also start the game
     normally.

007Launcher.exe options
  007Launcher.exe                 open the launcher window (same as -ui)
  007Launcher.exe -launch         start the server if needed and launch the game
  007Launcher.exe -start-server   start the server in the background
  007Launcher.exe -patch          patch 007FirstLight.exe on disk (keeps .bak)
  007Launcher.exe -check          show patch state of the exe
  007Launcher.exe -restore        undo the on-disk patch
  007Launcher.exe -hosts add      add the hosts entries (or: -hosts remove)
  007Launcher.exe -exe <path>     use a specific 007FirstLight.exe
  007Launcher.exe -no-server      launch the game without starting Octopussy.exe

Settings
  The launcher keeps its settings in launcher.json in this folder and passes
  them to the server it starts. Until you first save them, it uses the values
  below that the installer chose.

Server environment variables (set in HKCU\Environment by the installer; used
when Octopussy.exe is started without the launcher)
  OCTOPUSSY_ADDR                    127.0.0.1:80
  OCTOPUSSY_SEED_FINISHED_CAMPAIGN  1 = new profiles start with the campaign
                                    story challenges completed (if chosen at install)

Progress
  Profiles are stored in octopussy.db in this folder. Back up that file to keep
  your progress, or use the Profiles page to back up, restore or reset it.

Uninstall
  Removes the program, the hosts block it added and the environment variables;
  undoes the game exe patch if it was patched by the launcher.
