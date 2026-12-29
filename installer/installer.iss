; Octopussy server installer for 007 First Light.
; Installs the server and the game launcher/patcher, with optional start-at-login,
; finished-campaign seeding, game exe patching and hosts-file entries.

#define MyAppName "Octopussy Server"
#define MyAppVersion "1.4.1v2"
#define MyAppPublisher "Octopussy"
#define MyServer "Octopussy.exe"
#define MyLauncher "007Launcher.exe"

[Setup]
AppId={{6C1D3B9E-2B3A-4D0B-9E5E-0C9A7E6A1F11}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={localappdata}\Octopussy
DefaultGroupName=Octopussy
DisableProgramGroupPage=yes
PrivilegesRequired=admin
OutputDir=dist
OutputBaseFilename=Octopussy-Setup-{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayName={#MyAppName}
UninstallDisplayIcon={app}\{#MyLauncher}

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "autostart"; Description: "Start the Octopussy server when Windows starts"; GroupDescription: "Server integration:"
Name: "seed"; Description: "Seed new profiles with a finished-campaign state"; GroupDescription: "Server integration:"
Name: "blobs"; Description: "Install the online blob store (card art, UI images, menu data; 320 MB)"; GroupDescription: "Server integration:"
Name: "patchgame"; Description: "Patch the game exe now (keeps 007FirstLight.exe.bak as backup)"; GroupDescription: "Game:"

[Files]
Source: "build\{#MyServer}"; DestDir: "{app}"; Flags: ignoreversion
Source: "build\{#MyLauncher}"; DestDir: "{app}"; Flags: ignoreversion
Source: "README.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "build\blobs\*"; DestDir: "{app}\blobs"; Flags: ignoreversion recursesubdirs createallsubdirs; Tasks: blobs
Source: "build\blobdiff.json"; DestDir: "{app}"; Flags: ignoreversion; Tasks: blobs

[Icons]
Name: "{group}\Octopussy Launcher"; Filename: "{app}\{#MyLauncher}"; Parameters: "-ui"; WorkingDir: "{app}"
Name: "{userdesktop}\Octopussy Launcher"; Filename: "{app}\{#MyLauncher}"; Parameters: "-ui"; WorkingDir: "{app}"
Name: "{group}\007 First Light (Octopussy)"; Filename: "{app}\{#MyLauncher}"; Parameters: "-launch"; WorkingDir: "{app}"
Name: "{userdesktop}\007 First Light (Octopussy)"; Filename: "{app}\{#MyLauncher}"; Parameters: "-launch"; WorkingDir: "{app}"

[InstallDelete]
; Replaced by the launcher and the Run entry below.
Type: files; Name: "{group}\Octopussy Server.lnk"
Type: files; Name: "{userstartup}\Octopussy Server.lnk"

[UninstallDelete]
Type: filesandordirs; Name: "{app}\ui-profile"
Type: files; Name: "{app}\launcher-ui.url"

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: string; ValueName: "OCTOPUSSY_ADDR"; ValueData: "127.0.0.1:80"; Flags: uninsdeletevalue
Root: HKCU; Subkey: "Environment"; ValueType: string; ValueName: "OCTOPUSSY_SEED_FINISHED_CAMPAIGN"; ValueData: "1"; Flags: uninsdeletevalue; Tasks: seed
Root: HKCU; Subkey: "Environment"; ValueType: string; ValueName: "OCTOPUSSY_SEED_FINISHED_CAMPAIGN"; ValueData: ""; Flags: deletevalue; Tasks: not seed
; The launcher's "Start with Windows" setting manages the same value.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "Octopussy"; ValueData: """{app}\{#MyLauncher}"" -start-server"; Tasks: autostart
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: none; ValueName: "Octopussy"; Flags: uninsdeletevalue

[Run]
Filename: "{app}\{#MyLauncher}"; Parameters: "-patch -exe ""{code:GetGamePath}"""; Flags: runhidden waituntilterminated; Tasks: patchgame; Check: HasGamePath
Filename: "{app}\{#MyLauncher}"; Parameters: "-ui"; Description: "Open the Octopussy launcher"; Flags: nowait postinstall skipifsilent; WorkingDir: "{app}"

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/IM {#MyLauncher} /F"; Flags: runhidden; RunOnceId: "killlauncher"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM {#MyServer} /F"; Flags: runhidden; RunOnceId: "killserver"
Filename: "{app}\{#MyLauncher}"; Parameters: "-restore"; Flags: runhidden waituntilterminated; RunOnceId: "restoregame"

[Code]
const
  HostsFile = 'C:\Windows\System32\drivers\etc\hosts';
  HostsBegin = '# BEGIN Octopussy';
  HostsEnd = '# END Octopussy';

var
  GamePage: TInputFileWizardPage;
  HostsPage: TWizardPage;
  HostsExplain: TNewStaticText;
  HostsCheck: TNewCheckBox;

function GetGamePath(Param: string): string;
begin
  if GamePage <> nil then
    Result := Trim(GamePage.Values[0])
  else
    Result := '';
end;

function HasGamePath: Boolean;
begin
  Result := FileExists(GetGamePath(''));
end;

function JsonValue(const S, Key: string): string;
var
  P, Q: Integer;
  Rest: string;
begin
  Result := '';
  P := Pos('"' + Key + '"', S);
  if P = 0 then Exit;
  Rest := Copy(S, P + Length(Key) + 2, Length(S));
  Q := Pos('"', Rest);
  if Q = 0 then Exit;
  Rest := Copy(Rest, Q + 1, Length(Rest));
  Q := Pos('"', Rest);
  if Q = 0 then Exit;
  Result := Copy(Rest, 1, Q - 1);
end;

// Looks through Steam's libraryfolders.vdf for a library containing the game.
function DetectSteamLibraries(const SteamPath: string): string;
var
  VdfRaw: AnsiString;
  Vdf, Rest, Lib, Exe: string;
  P: Integer;
begin
  Result := '';
  if not LoadStringFromFile(AddBackslash(SteamPath) + 'steamapps\libraryfolders.vdf', VdfRaw) then Exit;
  Vdf := VdfRaw;
  Rest := Vdf;
  while True do
  begin
    P := Pos('"path"', Rest);
    if P = 0 then Exit;
    Rest := Copy(Rest, P + 6, Length(Rest));
    P := Pos('"', Rest);
    if P = 0 then Exit;
    Rest := Copy(Rest, P + 1, Length(Rest));
    P := Pos('"', Rest);
    if P = 0 then Exit;
    Lib := Copy(Rest, 1, P - 1);
    Rest := Copy(Rest, P + 1, Length(Rest));
    StringChangeEx(Lib, '\\', '\', True);
    Exe := AddBackslash(Lib) + 'steamapps\common\007 First Light\Retail\007FirstLight.exe';
    if FileExists(Exe) then
    begin
      Result := Exe;
      Exit;
    end;
  end;
end;

// Looks through Epic Games Launcher manifests for the installed game.
function DetectEpicGame: string;
var
  Dir, Content, Location, Exe: string;
  ContentRaw: AnsiString;
  FindRec: TFindRec;
begin
  Result := '';
  Dir := 'C:\ProgramData\Epic\EpicGamesLauncher\Data\Manifests';
  if FindFirst(Dir + '\*.item', FindRec) then
  begin
    repeat
      if ((FindRec.Attributes and FILE_ATTRIBUTE_DIRECTORY) = 0) and (Pos('.item', FindRec.Name) > 0) then
      begin
        if LoadStringFromFile(Dir + '\' + FindRec.Name, ContentRaw) then
        begin
          Content := ContentRaw;
          if Pos('007 First Light', Content) > 0 then
          begin
            Location := JsonValue(Content, 'InstallLocation');
            StringChangeEx(Location, '\\', '\', True);
            Exe := AddBackslash(Location) + 'Retail\007FirstLight.exe';
            if FileExists(Exe) then
            begin
              Result := Exe;
              FindClose(FindRec);
              Exit;
            end;
          end;
        end;
      end;
    until not FindNext(FindRec);
    FindClose(FindRec);
  end;
end;

function DetectGame: string;
var
  Candidate, SteamPath, SteamLib: string;
begin
  Result := '';
  // Steam registers each installed app under Uninstall\Steam App 3768760.
  if RegQueryStringValue(HKLM, 'SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Steam App 3768760', 'InstallLocation', Candidate) or
     RegQueryStringValue(HKCU, 'SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Steam App 3768760', 'InstallLocation', Candidate) then
  begin
    Candidate := AddBackslash(Candidate) + 'Retail\007FirstLight.exe';
    if FileExists(Candidate) then
    begin
      Result := Candidate;
      Exit;
    end;
  end;
  // Any Steam library folder.
  if RegQueryStringValue(HKCU, 'Software\Valve\Steam', 'SteamPath', SteamPath) or
     RegQueryStringValue(HKLM, 'SOFTWARE\WOW6432Node\Valve\Steam', 'InstallPath', SteamPath) then
  begin
    Candidate := AddBackslash(SteamPath) + 'steamapps\common\007 First Light\Retail\007FirstLight.exe';
    if FileExists(Candidate) then
    begin
      Result := Candidate;
      Exit;
    end;
    SteamLib := DetectSteamLibraries(SteamPath);
    if SteamLib <> '' then
    begin
      Result := SteamLib;
      Exit;
    end;
  end;
  // Epic Games Launcher manifests.
  Candidate := DetectEpicGame();
  if Candidate <> '' then
  begin
    Result := Candidate;
    Exit;
  end;
  // Common default locations.
  Candidate := 'C:\Games\007 First Light\Retail\007FirstLight.exe';
  if FileExists(Candidate) then
  begin
    Result := Candidate;
    Exit;
  end;
  Candidate := 'C:\Program Files (x86)\Steam\steamapps\common\007 First Light\Retail\007FirstLight.exe';
  if FileExists(Candidate) then
  begin
    Result := Candidate;
    Exit;
  end;
  Candidate := 'C:\Program Files\Epic Games\007 First Light\Retail\007FirstLight.exe';
  if FileExists(Candidate) then
  begin
    Result := Candidate;
    Exit;
  end;
end;

procedure InitializeWizard;
begin
  HostsPage := CreateCustomPage(wpSelectTasks,
    'Hosts file entries (optional)',
    'Optional fallback for the game''s IOI hostnames. The launcher patch already redirects them, so this is not needed for normal use.');
  HostsExplain := TNewStaticText.Create(HostsPage);
  HostsExplain.Parent := HostsPage.Surface;
  HostsExplain.Left := 0;
  HostsExplain.Top := 0;
  HostsExplain.Width := HostsPage.SurfaceWidth;
  HostsExplain.Height := ScaleY(180);
  HostsExplain.WordWrap := True;
  HostsExplain.Caption :=
    'Octopussy normally needs no hosts changes: the launcher rewrites the game''s config hostname (kconf.ioi-cloud.com -> 127.0.0.1) in memory or on disk, so the game already finds the local server.' + #13#10 + #13#10 +
    'The hosts entries (kconf.ioi-cloud.com, knt.online, pc-prod.knt.online, kauth-dev.ioi-cloud.com -> 127.0.0.1) do the same redirect at the DNS level. They are only a fallback for requests the patch does not rewrite, for example if you start the game without the launcher, or if a different game build uses another hostname. Without them the game still works through the launcher; an unpatched start could try to reach the real IOI servers instead.' + #13#10 + #13#10 +
    'The hosts file is a Windows system file, so adding the entries needs administrator rights. The block is marked (# BEGIN/END Octopussy) and is removed again on uninstall.';
  HostsCheck := TNewCheckBox.Create(HostsPage);
  HostsCheck.Parent := HostsPage.Surface;
  HostsCheck.Left := 0;
  HostsCheck.Top := ScaleY(190);
  HostsCheck.Width := HostsPage.SurfaceWidth;
  HostsCheck.Height := ScaleY(24);
  HostsCheck.Caption := 'Add the local hosts entries now (unchecked: not needed with the patched launcher)';
  HostsCheck.Checked := False;

  GamePage := CreateInputFilePage(wpSelectTasks,
    'Game installation',
    'Where is 007 First Light installed?',
    'Select 007FirstLight.exe. It is used to patch the game (optional) and is written to gamepath.txt for the launcher.');
  GamePage.Add('Path to 007FirstLight.exe:', 'Executable files|*.exe|All files|*.*', '.exe');
  GamePage.Values[0] := DetectGame();
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if (GamePage <> nil) and (CurPageID = GamePage.ID) and WizardIsTaskSelected('patchgame') and not HasGamePath then
  begin
    if MsgBox('No valid 007FirstLight.exe selected. Continue without patching the game?', mbConfirmation, MB_YESNO) <> IDYES then
      Result := False;
  end;
end;

procedure AddHosts();
var
  Lines: TArrayOfString;
  I, N: Integer;
  Found: Boolean;
begin
  N := 0;
  if LoadStringsFromFile(HostsFile, Lines) then
    N := GetArrayLength(Lines)
  else
    SetArrayLength(Lines, 0);

  Found := False;
  for I := 0 to N - 1 do
    if Pos(HostsBegin, Lines[I]) = 1 then
      Found := True;
  if Found then
    Exit;

  if not FileExists(HostsFile + '.octopussy.bak') then
    CopyFile(HostsFile, HostsFile + '.octopussy.bak', False);

  if (N > 0) and (Lines[N - 1] <> '') then
  begin
    SetArrayLength(Lines, N + 1);
    Lines[N] := '';
    N := N + 1;
  end;

  SetArrayLength(Lines, N + 6);
  Lines[N] := HostsBegin;
  Lines[N + 1] := '127.0.0.1 kconf.ioi-cloud.com';
  Lines[N + 2] := '127.0.0.1 knt.online';
  Lines[N + 3] := '127.0.0.1 pc-prod.knt.online';
  Lines[N + 4] := '127.0.0.1 kauth-dev.ioi-cloud.com';
  Lines[N + 5] := HostsEnd;
  SaveStringsToFile(HostsFile, Lines, False);
end;

procedure RemoveHosts();
var
  Lines, OutLines: TArrayOfString;
  I, N, M: Integer;
  Skipping, Found: Boolean;
begin
  if not LoadStringsFromFile(HostsFile, Lines) then
    Exit;
  N := GetArrayLength(Lines);
  SetArrayLength(OutLines, N);
  M := 0;
  Skipping := False;
  Found := False;
  for I := 0 to N - 1 do
  begin
    if Pos(HostsBegin, Lines[I]) = 1 then
    begin
      Skipping := True;
      Found := True;
    end
    else if Pos(HostsEnd, Lines[I]) = 1 then
      Skipping := False
    else if not Skipping then
    begin
      OutLines[M] := Lines[I];
      M := M + 1;
    end;
  end;
  if Found then
  begin
    SetArrayLength(OutLines, M);
    SaveStringsToFile(HostsFile, OutLines, False);
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  GamePath: string;
begin
  if CurStep = ssPostInstall then
  begin
    if HostsCheck.Checked then
      AddHosts();
    GamePath := GetGamePath('');
    if GamePath <> '' then
      SaveStringToFile(ExpandConstant('{app}\gamepath.txt'), GamePath, False);
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    RemoveHosts();
end;
