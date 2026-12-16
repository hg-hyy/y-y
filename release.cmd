@echo off
rem One-click release: run tests, build the Windows GUI exe, package it under dist\.
rem Usage: release.cmd [version] [-notest]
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
if exist "%OUT%" rmdir /s /q "%OUT%"
mkdir "%OUT%"
if errorlevel 1 (
  echo release failed: cannot create %OUT%
  exit /b 1
)

echo ==^> go build %OUT%\yy.exe
"%GO%" build -trimpath -ldflags "-s -w -H=windowsgui -X yy/internal/app.Version=%VERSION%" -o "%OUT%\yy.exe" ./cmd/yy
if errorlevel 1 (
  echo release failed: build failed
  exit /b 1
)

copy /y README.md "%OUT%\" >nul
if exist docs xcopy /e /i /y docs "%OUT%\docs" >nul

if exist "dist\%NAME%.zip" del /q "dist\%NAME%.zip"
echo ==^> package dist\%NAME%.zip
tar -a -cf "dist\%NAME%.zip" -C dist "%NAME%"
if errorlevel 1 (
  echo warning: zip step failed; release folder is at %OUT%
  exit /b 1
)
echo ==^> done: %OUT%\yy.exe and dist\%NAME%.zip
endlocal
