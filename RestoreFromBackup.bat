@echo off
setlocal
cd /d "%~dp0"

set "PGPASSWORD=billing"
set "PSQL=psql"
if exist "C:\Program Files\PostgreSQL\14\bin\psql.exe" set "PSQL=C:\Program Files\PostgreSQL\14\bin\psql.exe"

if not exist db-backup\billing-latest.sql (
  echo Backup file not found: db-backup\billing-latest.sql
  exit /b 1
)

"%PSQL%" -h 127.0.0.1 -p 5432 -U billing -d billing -v ON_ERROR_STOP=1 -f db-backup\billing-latest.sql >nul
if errorlevel 1 exit /b 1
echo Database restored from db-backup\billing-latest.sql
