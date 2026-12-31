@echo off
setlocal enabledelayedexpansion
cd /d "%~dp0"

set "APP_DIR=%~dp0"
if "%APP_DIR:~-1%"=="\" set "APP_DIR=%APP_DIR:~0,-1%"
set "PGBIN=%APP_DIR%\pgsql\bin"
set "PGDATA=%APP_DIR%\pgdata"
set "PGLOG=%APP_DIR%\postgres.log"

set "PGPASSWORD=billing"
set "PSQL=psql"
if exist "%PGBIN%\psql.exe" (
  set "PSQL=%PGBIN%\psql.exe"
  if not exist "%PGDATA%\PG_VERSION" (
    set "PWFILE=%TEMP%\pgpw_%RANDOM%.txt"
    >"!PWFILE!" <nul set /p "=billing"
    "%PGBIN%\initdb.exe" -D "%PGDATA%" -U billing --auth=scram-sha-256 --pwfile="!PWFILE!" >nul
    del /q "!PWFILE!" 2>nul
  )
  "%PGBIN%\pg_ctl.exe" -D "%PGDATA%" status >nul 2>&1
  if errorlevel 1 (
    "%PGBIN%\pg_ctl.exe" -D "%PGDATA%" -l "%PGLOG%" -o "-p 5432 -h 127.0.0.1" start >nul
  )
  "%PGBIN%\psql.exe" -h 127.0.0.1 -p 5432 -U billing -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='billing'" | findstr /b "1" >nul 2>&1
  if errorlevel 1 (
    "%PGBIN%\psql.exe" -h 127.0.0.1 -p 5432 -U billing -d postgres -c "CREATE DATABASE billing OWNER billing;" >nul
  )
) else if exist "C:\Program Files\PostgreSQL\14\bin\psql.exe" (
  set "PSQL=C:\Program Files\PostgreSQL\14\bin\psql.exe"
)

if not exist db-backup\billing-latest.sql (
  echo Backup file not found: db-backup\billing-latest.sql
  pause
  exit /b 1
)

"%PSQL%" -h 127.0.0.1 -p 5432 -U billing -d billing -v ON_ERROR_STOP=1 -f db-backup\billing-latest.sql >nul
if errorlevel 1 (
  echo Restore failed. Make sure PostgreSQL is running.
  pause
  exit /b 1
)
echo Database restored from db-backup\billing-latest.sql
pause
