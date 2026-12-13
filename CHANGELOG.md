# 0.3.0
- Native Windows x64 EXE, no Python runtime dependency.
- Dark modular UI, stereo FFT and four-band EQ, presets, gain, balance, limiter, recording history.
- WASAPI input/output capture and optional monitoring, WAV 24/32 float, RF64, saved settings.
- Native branch does not carry forward ASIO backend or manual sample-rate negotiation.


# 0.3.1
- Added persistent ON SOUND option beside REC.
- REC arms a sound-triggered recording when ON SOUND is enabled; REC again or STOP cancels the wait.
- Trigger uses raw-input stereo RMS: −45 dBFS threshold held for 80 ms.
- Added 500 ms processed-audio pre-roll so the beginning of speech/music is retained.
- Added WAITING FOR SOUND state and trigger settings hint in the transport panel.
- Added unit tests for trigger hold/reset and bounded pre-roll buffer.

# 0.3.2
- Direct WAV format buttons (PCM16, PCM24, float32), with persistent selection and recording/arming lock.
- Built-in streaming WASAPI file playback: per-row Play/Stop, global playback Stop, current track highlight and status. Uses selected monitor output or Windows default when none is selected.
- Per-row pencil opens Unicode rename dialog; preserves WAV extension and refuses to overwrite an existing file.
- Playback and renaming are disabled during recording/arming to avoid self-recording or file conflicts. REC stops playback first.
- WAV reader supports PCM16/24/32, float32 and RF64; tests cover roundtrip, malformed input, RF64, rename validation and PCM16 clipping.

# 0.3.3 — Studio UI
- Native GDI gradient surfaces, metallic knobs, stronger typography and colored section accents.
- Active and hover states, color-coded transport and library controls, highlighted playback row.
- Improved stereo LED meter rendering, clipping readout color, blue/cyan FFT bars, magenta EQ curve with separate EQ scale and selected preset highlighting.
- Dark native caption where supported. All audio, file and configuration behavior retained; existing native dialogs retained.
- 18 portable tests passed, including 2 new theme tests. Windows GUI cross-build successful; Windows visual/audio runtime acceptance pending.

# 0.3.4 — Wave Editor
- Added per-file scissors button, stereo waveform, start/end markers, fine nudge, selection preview/stop/reset.
- Lossless sample-frame trim to separate `_trim.wav` copy, collision-safe numbering, original retained. Async waveform scan and export; PCM16/24 and float32 stereo WAV/RF64.
- All previous recording, playback, settings and Studio UI retained. Windows runtime validation pending.

## v0.3.5
Prominent EDITOR and SETTINGS header buttons; dedicated settings page, seven languages and editable UTF-8 JSON catalogs with live switching. Existing audio engine retained. Prevent source/pair changes during sound wait or pending record.

## v0.3.6
- Header VST menu, + folder picker and FX rack; multi-folder recursive catalog, persistent folder paths and seven-language UI.
- Experimental VST2 x64 stereo float effects, max eight, bypass, order, removal and generic parameter adjustment; DSP insertion before final limiter.
- VST3 entries are detected but not loadable. No 32-bit, instrument, shell, native plugin GUI, session-state persistence or latency compensation.
- Native plugins load only after explicit user confirmation. Windows runtime validation pending.

## v0.3.7 — Advanced Wave Editor
- Zoom buttons and mouse wheel, fit, pan, overview navigation, time/beat/amplitude grids, live playback cursor and click-to-seek.
- Stereo selection, copy/cut/paste, keep range, one-step undo/redo, keyboard shortcuts, save range or apply entire working copy as a new WAV.
- Automatic BPM estimate (60–182 BPM, first 90 s), manual BPM adjustment and zero-anchored beat grid.
- Experimental duration-preserving granular pitch shift, ±12 semitones, applied to selected range.
- Import mono/stereo WAV clips or mix clipboard at cursor with independent mix gain, resampling, peak warning and explicit normalization. Mix is rendered into the working waveform, not a persistent multitrack project.
- Seven language catalogs updated; old settings and recording/VST modules retained. New editor bounded to 32 Mi stereo frames; larger compatible files use old streaming trim.

## v0.3.8 — Delete / Backspace
- Delete and Backspace remove the selected stereo frame range in the advanced editor, without changing its clipboard. Added localized Delete toolbar button and shortcut hint.
- Selection collapses to the splice point; following audio shifts left. Whole-track deletion is undoable, with empty export blocked. Peak calculation handles empty tracks and clamps ranges.
- 41 portable tests passed; Windows x64 GUI and Windows test binary cross-compiled. Windows runtime not tested.


# 0.3.9
- Added clickable © 2026 Label Babel · t.me/labelbabel to the studio and settings footers.
- Updated app version and README attribution. No audio changes.
