@echo off
cd /d "%~dp0"
go test ./... || exit /b 1
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H windowsgui" -o AYA_Recorder_v0.3.9_Windows_x64.exe . || exit /b 1
