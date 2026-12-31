@echo off
setlocal enabledelayedexpansion
cd /d "%~dp0"

set "APP_DIR=%~dp0"
if "%APP_DIR:~-1%"=="\" set "APP_DIR=%APP_DIR:~0,-1%"

set "PGBIN=%APP_DIR%\pgsql\bin"
set "PGDATA=%APP_DIR%\pgdata"
set "PGLOG=%APP_DIR%\postgres.log"

if exist "%PGBIN%\pg_ctl.exe" (
  if not exist "%PGDATA%\PG_VERSION" (
    echo Initializing local PostgreSQL database...
    set "PWFILE=%TEMP%\pgpw_%RANDOM%.txt"
    >"!PWFILE!" <nul set /p "=billing"
    "%PGBIN%\initdb.exe" -D "%PGDATA%" -U billing --auth=scram-sha-256 --pwfile="!PWFILE!" >nul
    del /q "!PWFILE!" 2>nul
  )
  "%PGBIN%\pg_ctl.exe" -D "%PGDATA%" status >nul 2>&1
  if errorlevel 1 (
    "%PGBIN%\pg_ctl.exe" -D "%PGDATA%" -l "%PGLOG%" -o "-p 5432 -h 127.0.0.1" start >nul
  )
  set "PGPASSWORD=billing"
  "%PGBIN%\psql.exe" -h 127.0.0.1 -p 5432 -U billing -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='billing'" | findstr /b "1" >nul 2>&1
  if errorlevel 1 (
    "%PGBIN%\psql.exe" -h 127.0.0.1 -p 5432 -U billing -d postgres -c "CREATE DATABASE billing OWNER billing;" >nul
  )
)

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

"%SystemRoot%\System32\timeout.exe" /t 2 /nobreak >nul

if exist "C:\Program Files\Google\Chrome\Application\chrome.exe" (
  start "" "C:\Program Files\Google\Chrome\Application\chrome.exe" --app=http://127.0.0.1:8080 --new-window --window-size=1320,860
) else if exist "C:\Program Files (x86)\Google\Chrome\Application\chrome.exe" (
  start "" "C:\Program Files (x86)\Google\Chrome\Application\chrome.exe" --app=http://127.0.0.1:8080 --new-window --window-size=1320,860
) else (
  start "" http://127.0.0.1:8080
)
