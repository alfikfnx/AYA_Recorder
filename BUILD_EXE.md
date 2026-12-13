
## v0.3.4 sound-trigger mode
The Windows x64 build includes the persistent `ON SOUND` toggle beside REC. When enabled, REC arms the trigger instead of opening the file immediately. Trigger defaults: −45 dBFS stereo RMS for 80 ms; 500 ms pre-roll. STOP or the REC/CANCEL control cancels waiting.

## v0.3.5
`build_windows.bat` builds the single standalone Windows x64 EXE, including all seven embedded language catalogs. No external files required to launch.

## v0.3.6
`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -H windowsgui' -o AYA_Recorder_v0.3.9_Windows_x64.exe .`  Windows native VST fixture test is separate: `go test -run TestVST2NativeFixture -v` on Windows x64.
