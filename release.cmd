@echo off
rem One-click release: run tests, build with `go tool mygo build` (installer,
rem signed update archive and update manifest), package them under dist\ and
rem make a portable zip (yy.exe + README + LICENSE) that needs no installer.
rem Usage: release.cmd [version] [-notest]
rem
rem The version defaults to mygo.json's, which is what the updater compares
rem against and what a tag v<version> in GitHub Actions releases.
rem
rem Updates are signed with the key in MYGO_UPDATER_PRIVATE_KEY, or with
rem %APPDATA%\mygo\update-keys\mygo-update.key when that variable is not set
rem (mygo keygen writes it there). Without a key the build still makes the
rem installer, but no signed update files.
rem
rem The terminal library (ghostty-vt.dll) is embedded in yy.exe, so the
rem packaged release is a single executable. mygo build still copies the
rem DLL next to its own output (dist\mygo-build\windows-amd64\); it is not
rem part of the release folder or zip.
setlocal enabledelayedexpansion
cd /d "%~dp0"

set "GO=go"
where go >nul 2>nul || set "GO=%USERPROFILE%\.local\go\bin\go.exe"

set "VERSION="
set "NOTEST="
for %%A in (%*) do (
  if /I "%%~A"=="-notest" (
    set "NOTEST=1"
  ) else if /I "%%~A"=="--skip-tests" (
    set "NOTEST=1"
  ) else (
    set "VERSION=%%~A"
  )
)

if not defined VERSION (
  for /f "delims=" %%v in ('powershell -NoProfile -Command "(Get-Content -Raw mygo.json ^| ConvertFrom-Json).version" 2^>nul') do set "VERSION=%%v"
)
if not defined VERSION (
  for /f "delims=" %%v in ('git describe --tags --always --dirty 2^>nul') do set "VERSION=%%v"
)
if not defined VERSION set "VERSION=dev"
if "%VERSION:~0,1%"=="v" set "VERSION=%VERSION:~1%"

echo ==^> version: %VERSION%

if not defined MYGO_UPDATER_PRIVATE_KEY (
  if exist "%APPDATA%\mygo\update-keys\mygo-update.key" (
    set /p MYGO_UPDATER_PRIVATE_KEY=<"%APPDATA%\mygo\update-keys\mygo-update.key"
    echo ==^> signing updates with %APPDATA%\mygo\update-keys\mygo-update.key
  ) else (
    echo ==^> no update key: the build makes no signed update files
  )
)

if not defined NOTEST (
  echo ==^> go test ./...
  "%GO%" test ./...
  if errorlevel 1 (
    echo release failed: tests failed
    exit /b 1
  )
)

set "NAME=yy-%VERSION%-windows-amd64"
set "OUT=dist\%NAME%"
set "BUILD=dist\mygo-build"

echo ==^> go tool mygo build (windows-amd64)
rem mygo build passes its own ldflags to `go build`; the only way in for
rem -gcflags is GOFLAGS. It disables inlining, which drops ~3.3 MB of
rem duplicated inlined code and its function metadata from yy.exe.
rem nethttpomithttp2 drops the bundled HTTP/2 client and server (~0.5 MB);
rem yy talks HTTP/1.1 to model APIs and its remote page server. It is set
rem after the tests above so they still run the normal build.
set "MYGO_LDFLAGS=-X yy/internal/app.Version=%VERSION%"
set "GOFLAGS=-gcflags=all=-l -tags=nethttpomithttp2"
rem -max-size is a budget in MiB: yy.exe is 49.997 MiB after the 0.2.2 size
rem pass (zopfli-compressed embedded DLL and assets, recompressed icons, no
rem HTTP/2, GB18030 tables without x/text), so 50 is the cap the user asked
rem for and fails the build as soon as the binary grows past it.
"%GO%" tool mygo build -version "%VERSION%" -max-size 50 -o "%BUILD%"
set "GOFLAGS="
if errorlevel 1 (
  echo release failed: mygo build failed
  exit /b 1
)
if not exist "%BUILD%\windows-amd64\yy.exe" (
  echo release failed: %BUILD%\windows-amd64\yy.exe was not built
  exit /b 1
)

if exist "%OUT%" rmdir /s /q "%OUT%"
mkdir "%OUT%"
if errorlevel 1 (
  echo release failed: cannot create %OUT%
  exit /b 1
)

copy /y "%BUILD%\windows-amd64\yy.exe" "%OUT%\yy.exe" >nul
if errorlevel 1 (
  echo release failed: cannot copy yy.exe
  exit /b 1
)
rem The installer, the signed update archive's manifest and the install
rem script go with yy.exe when mygo build made them.
for %%F in ("%BUILD%\windows-amd64\yy-setup-*.exe" "%BUILD%\windows-amd64\update-windows-amd64.json" "%BUILD%\windows-amd64\install.ps1" "%BUILD%\windows-amd64\yy-*-windows-amd64.tar.gz") do (
  if exist "%%~F" copy /y "%%~F" "%OUT%\" >nul
)
if exist "%BUILD%\SHA256SUMS" copy /y "%BUILD%\SHA256SUMS" "%OUT%\" >nul
copy /y README.md "%OUT%\" >nul
if exist docs xcopy /e /i /y docs "%OUT%\docs" >nul

if exist "dist\%NAME%-portable" rmdir /s /q "dist\%NAME%-portable"
mkdir "dist\%NAME%-portable"
if errorlevel 1 (
  echo release failed: cannot create dist\%NAME%-portable
  exit /b 1
)
copy /y "%OUT%\yy.exe" "dist\%NAME%-portable\" >nul
copy /y README.md "dist\%NAME%-portable\" >nul
copy /y LICENSE "dist\%NAME%-portable\" >nul
if exist THIRD_PARTY_NOTICES.md copy /y THIRD_PARTY_NOTICES.md "dist\%NAME%-portable\" >nul

if exist "dist\%NAME%-portable.zip" del /q "dist\%NAME%-portable.zip"
echo ==^> package dist\%NAME%-portable.zip
rem Windows' own tar (bsdtar) writes zip with -a; a GNU tar earlier on
rem PATH would write a plain tar archive under a .zip name.
set "TAR=%SystemRoot%\System32\tar.exe"
if not exist "%TAR%" set "TAR=tar"
"%TAR%" -a -cf "dist\%NAME%-portable.zip" -C dist "%NAME%-portable"
if errorlevel 1 (
  echo warning: zip step failed; portable folder is at dist\%NAME%-portable
  exit /b 1
)
echo ==^> done: %OUT% and dist\%NAME%-portable.zip
endlocal
