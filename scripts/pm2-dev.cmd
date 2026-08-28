@echo off
setlocal
cd /d "%~dp0.."
if not exist logs mkdir logs
set "CARGO_BIN=%USERPROFILE%\.cargo\bin\cargo.exe"
if not exist "%CARGO_BIN%" (
  echo cargo.exe not found: %CARGO_BIN%
  exit /b 1
)
"%CARGO_BIN%" run -- --console telebrain.db
exit /b %ERRORLEVEL%
