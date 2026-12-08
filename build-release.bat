@echo off
setlocal

title Tech News Display - Release Build

echo ==================================================
echo   Tech News Display - Windows Release Builder
echo ==================================================
echo.

where go >nul 2>nul
if errorlevel 1 (
  echo ERROR: Go was not found on PATH.
  echo.
  echo Install Go once from:
  echo   https://go.dev/dl/
  echo.
  echo Then run this file again.
  goto :fail
)

set "ROOT=%~dp0"
set "APP_NAME=TechNewsDisplay"
set "RELEASE_DIR=%ROOT%release\portable"

echo Using project folder:
echo   %ROOT%
echo.
echo Checking Go toolchain...
go version
if errorlevel 1 (
  echo.
  echo ERROR: Go is installed but could not be started correctly.
  goto :fail
)
echo.
echo Creating release folder...

if not exist "%RELEASE_DIR%\data\" (
  mkdir "%RELEASE_DIR%\data"
  if errorlevel 1 goto :fail
)

pushd "%ROOT%"
if errorlevel 1 goto :fail
for %%F in (config.json README.md LICENSE THIRD-PARTY-NOTICES.txt install-boot-startup.bat uninstall-boot-startup.bat) do (
  if not exist "%%F" (
    echo ERROR: Missing release file %%F.
    goto :packagingFailed
  )
)
set CGO_ENABLED=0
echo.
echo Building Windows executable...
go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o "%RELEASE_DIR%\%APP_NAME%.exe" .
if errorlevel 1 (
  popd
  echo.
  echo ERROR: Go build failed.
  goto :fail
)

if not exist "%RELEASE_DIR%\config.json" (
  copy /Y config.json "%RELEASE_DIR%\config.json" >nul
  if errorlevel 1 goto :packagingFailed
)
for %%F in (README.md LICENSE THIRD-PARTY-NOTICES.txt install-boot-startup.bat uninstall-boot-startup.bat) do (
  copy /Y "%%F" "%RELEASE_DIR%\%%F" >nul
  if errorlevel 1 goto :packagingFailed
)
popd

echo.
echo SUCCESS: Portable release created.
echo.
echo EXE:
echo   %RELEASE_DIR%\%APP_NAME%.exe
echo.
echo Double-click the exe to start the server.
echo The app will open a local status page that shows the LAN URL for your iPhone or tablet.
echo.
echo Optional: run install-boot-startup.bat from the release folder as Administrator
echo to start the app automatically at Windows boot before user sign-in.
goto :end

:packagingFailed
popd
:fail
echo.
echo Build did not complete.
set "EXIT_CODE=1"
goto :pause

:end
set "EXIT_CODE=0"

:pause
echo.
pause
exit /b %EXIT_CODE%
