@echo off
setlocal
cd /d "%~dp0"

set "SCRIPT=%~dp0BackupToGitHub.bat"
schtasks /Create /TN "BillingAppAutoBackup" /TR "\"%SCRIPT%\"" /SC HOURLY /MO 6 /F
if errorlevel 1 (
  echo Could not create scheduled task. Try running as Administrator.
  pause
  exit /b 1
)
echo Scheduled automatic GitHub backup every 6 hours (BillingAppAutoBackup).
pause
