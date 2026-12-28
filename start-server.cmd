@echo off
setlocal
cd /d "%~dp0"

rem Listen on localhost only; override by setting OCTOPUSSY_ADDR before running.
if not defined OCTOPUSSY_ADDR set "OCTOPUSSY_ADDR=127.0.0.1:80"

rem Prefer a local build, then the prebuilt copy, then build with Go if available.
set "EXE=%~dp0Octopussy.exe"
if not exist "%EXE%" set "EXE=%LOCALAPPDATA%\Temp\octopussy-gotest\octopussy.exe"
if not exist "%EXE%" (
  where go >nul 2>&1
  if errorlevel 1 (
    echo Octopussy.exe was not found and Go is not installed.
    echo Install Go with: winget install GoLang.Go
    pause
    exit /b 1
  )
  echo Building Octopussy...
  go build -o "%~dp0Octopussy.exe" . || (
    echo Build failed.
    pause
    exit /b 1
  )
  set "EXE=%~dp0Octopussy.exe"
)

echo Starting Octopussy on %OCTOPUSSY_ADDR% ^(Ctrl+C to stop^)...
"%EXE%"
if errorlevel 1 (
  echo.
  echo The server exited with an error. Is another copy already running on this port?
  pause
)
