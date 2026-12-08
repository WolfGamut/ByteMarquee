@echo off
setlocal EnableExtensions

title Tech News Display - Boot Startup Installer

set "TASK_NAME=TechNewsDisplay"
set "APP_EXE=%~dp0TechNewsDisplay.exe"
set "QUIET=0"
if /I "%~1"=="/quiet" set "QUIET=1"

if not exist "%APP_EXE%" (
  echo ERROR: TechNewsDisplay.exe was not found next to this script.
  echo.
  echo Run this script from the portable release folder.
  goto :fail
)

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

echo Installing Windows startup task...
echo.
echo App:
echo   %APP_EXE%
echo.

powershell -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference = 'Stop'; $action = New-ScheduledTaskAction -Execute '%APP_EXE%' -Argument '--background'; $trigger = New-ScheduledTaskTrigger -AtStartup; $trigger.Delay = 'PT30S'; $principal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -RunLevel Highest; $settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit (New-TimeSpan -Seconds 0); Register-ScheduledTask -TaskName '%TASK_NAME%' -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null"
if errorlevel 1 (
  echo.
  echo ERROR: Could not create the startup task.
  goto :fail
)

echo.
echo Starting the task now...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Start-ScheduledTask -TaskName '%TASK_NAME%'" >nul 2>nul
if errorlevel 1 (
  echo The task was installed, but Windows did not start it immediately.
  echo It will start automatically on the next boot.
) else (
  echo The task was started. If the app was already running, this new instance may exit because the port is already in use.
)

echo.
echo Installed.
echo.
echo Task:
echo   %TASK_NAME%
echo Runs as:
echo   LocalSystem
echo Trigger:
echo   Windows startup, before user sign-in, after a 30 second delay
echo Command:
echo   "%APP_EXE%" --background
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
