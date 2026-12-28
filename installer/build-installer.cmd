@echo off
setlocal
rem Builds Octopussy.exe + 007Launcher.exe into installer\build and compiles the
rem Inno Setup installer into installer\dist.
rem
rem Requires Go (or a portable toolchain on PATH) and Inno Setup 6/7 (ISCC.exe).
rem Usage: build-installer.cmd [path\to\ISCC.exe]
set "HERE=%~dp0"
set "ROOT=%HERE%.."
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
mkdir "%HERE%build" 2>nul
pushd "%ROOT%"
go build -o "%HERE%build\Octopussy.exe" . || exit /b 1
go build -o "%HERE%build\007Launcher.exe" ./cmd/007launcher || exit /b 1
popd
"%ISCC%" "%HERE%installer.iss" || exit /b 1
echo Built: %HERE%dist\Octopussy-Setup-1.0.exe
