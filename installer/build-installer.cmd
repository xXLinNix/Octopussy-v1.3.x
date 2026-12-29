@echo off
setlocal
rem Builds Octopussy.exe + 007Launcher.exe into installer\build and compiles the
rem Inno Setup installer into installer\dist.
rem
rem Requires Go (or a portable toolchain on PATH) and Inno Setup 6/7 (ISCC.exe).
rem The online blob store (blobs\ + blobdiff.json) is staged into installer\build
rem from %LOCALAPPDATA%\Octopussy; set OCTOPUSSY_BLOBS_SRC to use another folder.
rem Usage: build-installer.cmd [path\to\ISCC.exe]
set "HERE=%~dp0"
set "ROOT=%HERE%.."
set "VERSION=1.4.1v3"
set "ISCC=%~1"
if not defined ISCC (
  for %%I in (ISCC.exe) do if not "%%~$PATH:I"=="" set "ISCC=%%~$PATH:I"
)
if not defined ISCC if exist "%LOCALAPPDATA%\Programs\Inno Setup 7\ISCC.exe" set "ISCC=%LOCALAPPDATA%\Programs\Inno Setup 7\ISCC.exe"
if not defined ISCC if exist "%ProgramFiles(x86)%\Inno Setup 6\ISCC.exe" set "ISCC=%ProgramFiles(x86)%\Inno Setup 6\ISCC.exe"
if not defined ISCC (
  echo ISCC.exe not found. Install Inno Setup or pass its path as the first argument.
  exit /b 1
)
set "BLOBS_SRC=%OCTOPUSSY_BLOBS_SRC%"
if not defined BLOBS_SRC set "BLOBS_SRC=%LOCALAPPDATA%\Octopussy"
if not exist "%BLOBS_SRC%\blobs\blobcache.json" (
  echo Blob store not found in "%BLOBS_SRC%\blobs".
  echo Run the server once with the blob store in place, or set OCTOPUSSY_BLOBS_SRC.
  exit /b 1
)
mkdir "%HERE%build" 2>nul
echo Staging blob store from %BLOBS_SRC% ...
robocopy "%BLOBS_SRC%\blobs" "%HERE%build\blobs" /MIR /NFL /NDL /NJH /NJS /NP >nul
if errorlevel 8 (
  echo Failed to stage blobs.
  exit /b 1
)
copy /Y "%BLOBS_SRC%\blobdiff.json" "%HERE%build\blobdiff.json" >nul || exit /b 1
pushd "%ROOT%"
go build -o "%HERE%build\Octopussy.exe" . || exit /b 1
go build -ldflags "-H=windowsgui -X main.version=%VERSION%" -o "%HERE%build\007Launcher.exe" ./cmd/007launcher || exit /b 1
popd
"%ISCC%" "%HERE%installer.iss" || exit /b 1
echo Built: %HERE%dist\Octopussy-Setup-%VERSION%.exe
