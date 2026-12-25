@echo off
setlocal EnableExtensions DisableDelayedExpansion
title Zazzop CS2 Optimizations

rem A ZIP opened in Explorer extracts only this file, to a temporary folder.
if not exist "%~dp0Install.ps1" goto :incomplete
if not exist "%~dp0src\Core\Prerequisites.ps1" goto :incomplete

rem By full path: a powershell.exe from another folder must not get administrator rights.
set "ZPS=%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe"
if exist "%SystemRoot%\Sysnative\WindowsPowerShell\v1.0\powershell.exe" set "ZPS=%SystemRoot%\Sysnative\WindowsPowerShell\v1.0\powershell.exe"

rem Started from PowerShell 7, this holds folders whose modules Windows PowerShell cannot load. Empty means default.
set "PSModulePath="

rem Install.ps1 checks the PC first and asks for administrator rights itself, once.
"%ZPS%" -NoProfile -ExecutionPolicy Bypass -File "%~dp0Install.ps1" %*
set "ZCODE=%ERRORLEVEL%"

rem 9: the installation goes on in the administrator window. With arguments it runs unattended: no pause.
if "%ZCODE%"=="9" exit /b 0
if not "%~1"=="" exit /b %ZCODE%
echo.
pause
exit /b %ZCODE%

:incomplete
echo.
echo   The other files of Zazzop CS2 Optimizations are missing next to Install.bat.
echo.
echo   Extract the ZIP first: right-click the ZIP file, choose "Extract All...",
echo   open the new folder and start Install.bat there.
echo.
if "%~1"=="" pause
exit /b 5
