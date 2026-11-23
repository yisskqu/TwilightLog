@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

where pnpm >nul 2>&1
if errorlevel 1 (
  echo [TwilightLog] pnpm not found. Install pnpm first.
  pause
  exit /b 1
)

netstat -ano | findstr ":4321" | findstr "LISTENING" >nul 2>&1
if not errorlevel 1 (
  echo [TwilightLog] Dev server is already running.
  start "" "http://localhost:4321/"
  exit /b 0
)

if not exist "node_modules" (
  echo [TwilightLog] Installing dependencies...
  call pnpm install
  if errorlevel 1 (
    echo [TwilightLog] pnpm install failed.
    pause
    exit /b 1
  )
)

echo [TwilightLog] Starting dev server...
set "CADDY_PORT=8080"
for /f "tokens=2 delims==" %%A in ('findstr /b /c:"CADDY_PORT=" .env 2^>nul') do set "CADDY_PORT=%%A"
set "API_ORIGIN=http://localhost:%CADDY_PORT%"
set "API_BASE_URL=http://localhost:%CADDY_PORT%"
start "TwilightLog Dev" cmd /k "set API_ORIGIN=http://localhost:%CADDY_PORT%&& set API_BASE_URL=http://localhost:%CADDY_PORT%&& pnpm dev:web"
ping -n 5 127.0.0.1 >nul
start "" "http://localhost:4321/"
echo [TwilightLog] Web: http://localhost:4321/
echo [TwilightLog] Use stop-dev.bat to stop the server.
exit /b 0
