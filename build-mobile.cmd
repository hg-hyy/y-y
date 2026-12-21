@echo off
rem One-click Android build for the phone app in mobile/ ("yy 远程").
rem Runs the mobile module tests, builds with `go tool mygo build`, and copies
rem the APK to dist\ next to the desktop release output.
rem Usage: build-mobile.cmd [-arm64] [-universal] [-all] [-notest]
rem
rem   (no flag)   arm64-v8a APK only: smallest, for real phones
rem   -arm64      same as no flag
rem   -universal  every ABI (arm64-v8a, armeabi-v7a, x86_64), larger APK
rem   -all        build arm64 and universal one after the other
rem   -notest     skip the mobile tests
rem
rem Output: mobile\dist\android\<slug>-<version>.apk and .aab, copied to
rem dist\<slug>-<version>-android-arm64.apk or -android-universal.apk.
rem The slug and version come from mobile\mygo.json.
rem
rem Needs the Android SDK with an NDK, a JDK and the Gradle mirror configured
rem in mobile\mygo.json; `go tool mygo doctor` checks the toolchain. The APK
rem is signed with the debug key unless mobile\mygo.json sets
rem android.keystore, which Google Play requires.
setlocal enabledelayedexpansion
cd /d "%~dp0"

set "GO=go"
where go >nul 2>nul || set "GO=%USERPROFILE%\.local\go\bin\go.exe"

set "ARM64="
set "UNIVERSAL="
set "NOTEST="
for %%A in (%*) do (
  if /I "%%~A"=="-arm64" (
    set "ARM64=1"
  ) else if /I "%%~A"=="--arm64" (
    set "ARM64=1"
  ) else if /I "%%~A"=="-universal" (
    set "UNIVERSAL=1"
  ) else if /I "%%~A"=="--universal" (
    set "UNIVERSAL=1"
  ) else if /I "%%~A"=="-all" (
    set "ARM64=1"
    set "UNIVERSAL=1"
  ) else if /I "%%~A"=="-notest" (
    set "NOTEST=1"
  ) else if /I "%%~A"=="--skip-tests" (
    set "NOTEST=1"
  ) else (
    echo unknown option: %%~A
    echo usage: build-mobile.cmd [-arm64] [-universal] [-all] [-notest]
    exit /b 1
  )
)
if not defined ARM64 if not defined UNIVERSAL set "ARM64=1"

set "SLUG="
set "VERSION="
for /f "delims=" %%v in ('powershell -NoProfile -Command "$c = ConvertFrom-Json (Get-Content -Raw 'mobile\mygo.json'); $c.slug" 2^>nul') do set "SLUG=%%v"
for /f "delims=" %%v in ('powershell -NoProfile -Command "$c = ConvertFrom-Json (Get-Content -Raw 'mobile\mygo.json'); $c.version" 2^>nul') do set "VERSION=%%v"
if not defined SLUG set "SLUG=yy-remote"
if not defined VERSION set "VERSION=dev"
echo ==^> %SLUG% %VERSION%

if not defined NOTEST (
  echo ==^> cd mobile ^&^& go test ./...
  pushd mobile
  "%GO%" test ./... -count=1
  if errorlevel 1 (
    popd
    echo build failed: mobile tests failed
    exit /b 1
  )
  popd
)

if defined ARM64 (
  echo ==^> go tool mygo build -platform android/arm64 mobile
  "%GO%" tool mygo build -platform android/arm64 mobile
  if errorlevel 1 (
    echo build failed: mygo build failed; run "go tool mygo doctor" to check the Android SDK, NDK and JDK
    exit /b 1
  )
  call :publish arm64
  if errorlevel 1 exit /b 1
)

if defined UNIVERSAL (
  echo ==^> go tool mygo build -platform android mobile
  "%GO%" tool mygo build -platform android mobile
  if errorlevel 1 (
    echo build failed: mygo build failed; run "go tool mygo doctor" to check the Android SDK, NDK and JDK
    exit /b 1
  )
  call :publish universal
  if errorlevel 1 exit /b 1
)

echo ==^> done
exit /b 0

:publish
set "ABI=%~1"
set "APK=mobile\dist\android\%SLUG%-%VERSION%.apk"
if not exist "%APK%" (
  echo build failed: %APK% was not built
  exit /b 1
)
if not exist dist mkdir dist
set "OUT=dist\%SLUG%-%VERSION%-android-%ABI%.apk"
copy /y "%APK%" "%OUT%" >nul
if errorlevel 1 (
  echo build failed: cannot copy %APK%
  exit /b 1
)
for %%F in ("%OUT%") do set "SIZE=%%~zF"
echo ==^> %OUT% %SIZE% bytes
exit /b 0
