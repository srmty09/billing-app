@echo off
setlocal
cd /d "%~dp0"

set "PGPASSWORD=billing"
set "PG_DUMP=pg_dump"
if exist "%~dp0pgsql\bin\pg_dump.exe" (
  set "PG_DUMP=%~dp0pgsql\bin\pg_dump.exe"
) else if exist "C:\Program Files\PostgreSQL\14\bin\pg_dump.exe" (
  set "PG_DUMP=C:\Program Files\PostgreSQL\14\bin\pg_dump.exe"
)

if not exist db-backup mkdir db-backup
"%PG_DUMP%" -h 127.0.0.1 -p 5432 -U billing -d billing --clean --if-exists --no-owner --no-privileges --exclude-table-data=public.user_sessions -f db-backup\billing-latest.sql
if errorlevel 1 exit /b 1

git add -A
git diff --cached --quiet
if %errorlevel%==0 (
  echo No changes to backup.
  exit /b 0
)

git commit -m "Auto backup (Windows)"
git push -u origin main
echo Backup pushed to GitHub.
