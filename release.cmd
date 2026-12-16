@echo off
rem One-click release: run tests, build with `go tool mygo build`, package yy.exe under dist\.
rem Usage: release.cmd [version] [-notest]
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
  for /f "delims=" %%v in ('git describe --tags --always --dirty 2^>nul') do set "VERSION=%%v"
)
if not defined VERSION set "VERSION=dev"

echo ==^> version: %VERSION%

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
set "MYGO_LDFLAGS=-X yy/internal/app.Version=%VERSION%"
"%GO%" tool mygo build -skip-installer -version "%VERSION%" -o "%BUILD%"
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
copy /y README.md "%OUT%\" >nul
if exist docs xcopy /e /i /y docs "%OUT%\docs" >nul

if exist "dist\%NAME%.zip" del /q "dist\%NAME%.zip"
echo ==^> package dist\%NAME%.zip
rem Windows' own tar (bsdtar) writes zip with -a; a GNU tar earlier on
rem PATH would write a plain tar archive under a .zip name.
set "TAR=%SystemRoot%\System32\tar.exe"
if not exist "%TAR%" set "TAR=tar"
"%TAR%" -a -cf "dist\%NAME%.zip" -C dist "%NAME%"
if errorlevel 1 (
  echo warning: zip step failed; release folder is at %OUT%
  exit /b 1
)
echo ==^> done: %OUT%\yy.exe and dist\%NAME%.zip
endlocal
