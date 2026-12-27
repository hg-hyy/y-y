@echo off
rem Builds yy.exe as a GUI app: no console window, and the header drags the window.
setlocal

set "GO=go"
where go >nul 2>nul || set "GO=%USERPROFILE%\.local\go\bin\go.exe"

rem -gcflags "all=-l" disables inlining, which drops ~3.3 MB of duplicated
rem inlined code and its function metadata from yy.exe; nethttpomithttp2
rem drops the bundled HTTP/2 client and server (~0.5 MB), matching the
rem release build (release.cmd).
"%GO%" build -trimpath -tags nethttpomithttp2 -gcflags "all=-l" -ldflags "-s -w -H=windowsgui" -o yy.exe ./cmd/yy
if errorlevel 1 (
  echo build failed
  exit /b 1
)
echo built yy.exe
