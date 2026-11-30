@echo off
setlocal enabledelayedexpansion

echo === Reading version from internal\version\version.go ===
for /f "tokens=4 delims= " %%a in ('findstr /r /c:"const Version =" internal\version\version.go') do (
    set "RAW_VER=%%a"
)
set "APP_VERSION=%RAW_VER:"=%"
if "%APP_VERSION%"=="" (
    echo ERROR: Failed to parse Version from internal\version\version.go
    exit /b 1
)
echo Version: %APP_VERSION%

echo === Building Vue 3 frontend ===
pushd frontend
call npm.cmd ci
if errorlevel 1 (
    call npm.cmd install
    if errorlevel 1 exit /b 1
)
call npm.cmd run build
if errorlevel 1 exit /b 1
popd

echo === Building Wails Windows portable executable ===
if exist dist rmdir /s /q dist
mkdir dist
set "STAGE_DIR=dist\vtb_asmr_tool-%APP_VERSION%"
mkdir "%STAGE_DIR%"

go build -trimpath -tags desktop,production -ldflags="-s -w -H windowsgui" -o "%STAGE_DIR%\vtb_asmr_tool.exe" ./cmd/desktop
if errorlevel 1 (
    echo ERROR: Go desktop build failed
    exit /b 1
)

echo === Copying data.sample to portable data directory ===
xcopy /E /I /Y data.sample "%STAGE_DIR%\data" >nul

echo === Packaging dist\vtb_asmr_tool-%APP_VERSION%.zip ===
powershell -NoProfile -Command "Compress-Archive -Path '%STAGE_DIR%\*' -DestinationPath 'dist\vtb_asmr_tool-%APP_VERSION%.zip' -Force"
if errorlevel 1 exit /b 1

if exist build\bin rmdir /s /q build\bin

echo === Done: dist\vtb_asmr_tool-%APP_VERSION%.zip ===
endlocal
