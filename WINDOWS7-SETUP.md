# Windows 7 (64-bit) Setup Guide

## 1. One-time installs on the Windows 7 laptop
1. **PostgreSQL 14.x (64-bit)** (last PostgreSQL version supporting Windows 7):
   - Download from EDB (`postgresql-14.x-windows-x64.exe`).
   - During install, keep port `5432`, then open **pgAdmin / SQL Shell (psql)** and run:
     ```sql
     CREATE USER billing WITH PASSWORD 'billing';
     CREATE DATABASE billing OWNER billing;
     ```
2. **Git for Windows** (if you want GitHub backup/restore from the app).
3. **Google Chrome** (for PDF generation & app window).

## 2. Run & Recover
1. Copy/clone this folder to `C:\billing-app` (the compiled Windows 7 binary is at `dist\billing-app-win7-amd64.exe`).
2. Double-click **`RestoreFromBackup.bat`** to restore all bills, customers, items, settings, logo, and login (`admin` / `rabi_1975`, PIN `4862`).
3. Double-click **`BillingApp.bat`** to launch the app!
