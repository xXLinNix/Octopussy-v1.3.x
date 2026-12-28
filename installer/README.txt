Octopussy Server for 007 First Light
====================================

What this installs
  Octopussy.exe       local backend for 007 First Light (listens on 127.0.0.1:80)
  007Launcher.exe     starts the game pointed at the local server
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
  1. Start the server (Start Menu: "Octopussy Server", or it starts with Windows
     if you chose that option). The first run creates octopussy.db and logs\
     in this folder.
  2. Start the game with the "007 First Light (Octopussy)" shortcut (Desktop or
     Start Menu). The launcher patches the game in memory, starting Octopussy
     first if it is not already running.
  3. If you patched the game exe during setup, you can also start the game
     normally.

007Launcher.exe options
  007Launcher.exe                 launch the game with the in-memory patch
  007Launcher.exe -patch          patch 007FirstLight.exe on disk (keeps .bak)
  007Launcher.exe -check          show patch state of the exe
  007Launcher.exe -restore        restore the exe from 007FirstLight.exe.bak
  007Launcher.exe -exe <path>     use a specific 007FirstLight.exe
  007Launcher.exe -no-server      do not try to start Octopussy.exe

Server environment variables (set in HKCU\Environment by the installer)
  OCTOPUSSY_ADDR                    127.0.0.1:80
  OCTOPUSSY_SEED_FINISHED_CAMPAIGN  1 = new profiles start with the campaign
                                    story challenges completed (if chosen at install)

Progress
  Profiles are stored in octopussy.db in this folder. Back up that file to keep
  your progress. Delete it to start over.

Uninstall
  Removes the program, the hosts block it added and the environment variables;
  restores the game exe from its .bak if it was patched by the launcher.
