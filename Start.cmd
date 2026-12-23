@echo off
pushd "%~dp0" || exit /b 1
where npm >nul 2>&1
if not errorlevel 1 if not exist node_modules\@future-agi\omega-core\package.json call npm ci --ignore-scripts --no-audit --no-fund
where go >nul 2>&1
if errorlevel 1 (
  echo Install Go 1.22 or newer from https://go.dev/dl/ and run Start.cmd again.
  pause
  popd
  exit /b 1
)
go run -buildvcs=false .
if errorlevel 1 pause
popd
