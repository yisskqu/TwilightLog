@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion
cd /d "%~dp0"

set FOUND=0
for /f "tokens=5" %%p in ('netstat -ano ^| findstr ":4321" ^| findstr "LISTENING"') do (
  echo [TwilightLog] Stopping PID %%p ...
  taskkill /F /T /PID %%p >nul 2>&1
  set FOUND=1
)

taskkill /F /T /FI "WINDOWTITLE eq TwilightLog Dev*" >nul 2>&1

if "!FOUND!"=="1" (
  echo [TwilightLog] Dev server stopped.
) else (
  echo [TwilightLog] No dev server found on port 4321.
)
ping -n 2 127.0.0.1 >nul
exit /b 0
