@echo off
setlocal enabledelayedexpansion
cd /d "%~dp0"

set "APP_DIR=%~dp0"
if "%APP_DIR:~-1%"=="\" set "APP_DIR=%APP_DIR:~0,-1%"

if not exist "%APP_DIR%\.env" (
  (
    echo DATABASE_URL=postgres://billing:billing@127.0.0.1:5432/billing?sslmode=disable
    echo ADDR=127.0.0.1:8080
  ) > "%APP_DIR%\.env"
)

for /f "usebackq tokens=1,* delims==" %%A in ("%APP_DIR%\.env") do (
  if not "%%A"=="" set "%%A=%%B"
)

set "EXE=%APP_DIR%\billing-app.exe"
if not exist "%EXE%" set "EXE=%APP_DIR%\dist\billing-app-win7-amd64.exe"
if not exist "%EXE%" (
  echo billing-app.exe not found!
  pause
  exit /b 1
)

start "" /B "%EXE%" >> "%APP_DIR%\billing-app.log" 2>&1

timeout /t 2 /nobreak >nul

if exist "C:\Program Files\Google\Chrome\Application\chrome.exe" (
  start "" "C:\Program Files\Google\Chrome\Application\chrome.exe" --app=http://127.0.0.1:8080 --new-window --window-size=1320,860
) else if exist "C:\Program Files (x86)\Google\Chrome\Application\chrome.exe" (
  start "" "C:\Program Files (x86)\Google\Chrome\Application\chrome.exe" --app=http://127.0.0.1:8080 --new-window --window-size=1320,860
) else (
  start "" http://127.0.0.1:8080
)
