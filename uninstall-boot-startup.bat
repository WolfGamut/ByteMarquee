@echo off
setlocal EnableExtensions

title Tech News Display - Boot Startup Uninstaller

set "TASK_NAME=TechNewsDisplay"
set "QUIET=0"
if /I "%~1"=="/quiet" set "QUIET=1"

net session >nul 2>nul
if errorlevel 1 (
  echo Requesting administrator permission...
  if "%QUIET%"=="1" (
    powershell -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%~f0' -ArgumentList '/quiet' -Verb RunAs -Wait"
  ) else (
    powershell -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  )
  exit /b
)

echo Stopping the Windows startup task if it is running...
schtasks /End /TN "%TASK_NAME%" >nul 2>nul

echo Removing Windows startup task...
schtasks /Delete /TN "%TASK_NAME%" /F
if errorlevel 1 (
  echo.
  echo ERROR: Could not remove the startup task. It may not be installed.
  goto :fail
)

echo.
echo Removed.
goto :success

:fail
set "EXIT_CODE=1"
goto :pause

:success
set "EXIT_CODE=0"

:pause
if "%QUIET%"=="1" exit /b %EXIT_CODE%
echo.
pause
exit /b %EXIT_CODE%
