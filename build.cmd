@echo off
rem Builds yy.exe as a GUI app: no console window, and the header drags the window.
setlocal

set "GO=go"
where go >nul 2>nul || set "GO=%USERPROFILE%\.local\go\bin\go.exe"

"%GO%" build -trimpath -ldflags "-s -w -H=windowsgui" -o yy.exe ./cmd/yy
if errorlevel 1 (
  echo build failed
  exit /b 1
)
echo built yy.exe
