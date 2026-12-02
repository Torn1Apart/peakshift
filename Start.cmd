@echo off
setlocal
pushd "%~dp0" || exit /b 1

where go.exe >nul 2>&1
if errorlevel 1 (
    echo Go was not found. Install Go 1.23 or later and reopen this window.
    popd
    exit /b 1
)

echo Starting PeakShift. Open http://127.0.0.1:8090 after the server starts.
go run ./cmd/peakshift %*
set "peakshift_exit=%ERRORLEVEL%"
popd
exit /b %peakshift_exit%
