@echo off
setlocal
pushd "%~dp0" || exit /b 1
set "CGO_ENABLED=0"
set "GOFLAGS=-tags=mygo_nowebview"
where.exe go.exe >nul 2>nul
if errorlevel 1 (
    echo Go 1.27.3 or later is required. Install Go and add it to PATH.
    set "result=1"
    goto done
)
if "%~1"=="" (
    go run ./tools/release -mode menu
) else (
    go run ./tools/release -mode %*
)
set "result=%errorlevel%"

:done
popd
if "%~1"=="" pause
exit /b %result%
