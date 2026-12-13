# AYA Recorder v0.3.9 — Studio Edition · Windows x64

Нативная автономная программа. Python, Go, BAT, виртуальный аудиокабель для запуска EXE не требуются. Windows 10/11 x64.

## Запись
1. Запустите `AYA_Recorder_v0.3.9_Windows_x64.exe`.
2. В SOURCE выберите INPUT для USB-микшера/микрофона или OUTPUT для колонок/наушников (WASAPI Loopback).
3. Запустите звук на выбранном устройстве. IN L/R показывает реальный вход, REC L/R — результат цифровой обработки. Spectrum — FFT обработанного стереосигнала.
4. Выберите папку кнопкой Folder и формат WAV 16-bit PCM, 24-bit PCM или 32-bit float. Частота — текущий формат Windows выбранного устройства (без искусственного повышения частоты). Для смены частоты измените свойства устройства Windows, затем переоткройте источник.
5. Установите Gain, Balance, четыре полосы EQ (ручки перетаскиваются мышью), при необходимости включите Limiter. REC начинает запись; PAUSE исключает интервал паузы из файла; STOP завершает файл. В истории кнопки ▶ и ■ запускают и останавливают встроенное воспроизведение. ✎ переименовывает WAV, сохраняя расширение. Для защиты от повторного захвата воспроизведение и переименование доступны только вне записи и ожидания. REC останавливает прослушивание. Выход выбирается в Monitor / Storage.
6. Флажок ON SOUND включает автоматический старт: нажмите REC, чтобы перейти в ожидание. Запись начнётся, когда RMS входного сигнала превысит −45 dBFS не менее 80 мс. В файл попадут последние 500 мс предзаписи, чтобы не обрезать атаку звука. Повторное нажатие REC или STOP отменяет ожидание.
7. Для loopback исходный звук продолжает играть. Monitor позволяет отправить обработанный звук на другой выход (например, наушники для микрофона). Не включайте мониторинг через акустику рядом с микрофоном: возможно акустическое эхо. При совпадении выхода захвата и мониторинга повторное воспроизведение блокируется.

https://github.com/alfikfnx/AYA_Recorder/blob/main/editor.png?raw=true

## Настройки
`%APPDATA%\AYA Recorder\native-settings.json`. Папка и базовые настройки предыдущего Python-рекордера импортируются при первом запуске, если обнаружен settings.json. WAV обновляет заголовок во время записи; RF64 используется для больших файлов.

## Ограничения
Это новая нативная реализация на Go, не упаковка прежнего Python GUI. Реальная запись, совместимость оборудования и интерфейс на Windows пока не проверены (сборка в Linux). Используется WASAPI shared/loopback, не ASIO, не FLAC и не MP3. Частота зависит от формата устройства Windows; 32-bit float не повышает исходную физическую разрядность АЦП. Защищённые и эксклюзивные потоки могут быть недоступны loopback. Точность восстановления длительной тишины loopback требует проверки на Windows. Лимитер цифровой, не исправляет клиппинг до АЦП. EXE не подписан сертификатом издателя.

## Сборка
Go 1.23+, стандартная библиотека, без сторонних пакетов.
```sh
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -H windowsgui' -o AYA_Recorder_v0.3.9_Windows_x64.exe .
```

## Studio UI v0.3.3
Обновлены основные панели, индикаторы, ручки EQ, спектр, кнопки и визуальные состояния. Цвета: синий — сигнал/формат, красный — запись/остановка, розовый — EQ, оранжевый — мониторинг. Исходные аудиомодули, форматы и настройки сохранены. Нативные диалоги Windows не перерисовывались.

## Wave Editor v0.3.4
Нажмите ✂ справа от файла. Зелёный маркер — начало, розовый — конец оставляемого фрагмента. Перетаскивайте мышью; кнопки ±10 ms / ±1 s уточняют границы. Preview проигрывает только выделение, Stop останавливает, Reset восстанавливает полную длину. SAVE TRIMMED COPY создаёт отдельный WAV с суффиксом `_trim` (или `_trim_2` и т. д.) в той же папке. Оригинал не изменяется. Редактор поддерживает стерео PCM16/24 и float32 WAV/RF64; дополнительные метаданные исходника не переносятся в копию. При записи или ожидании звука редактор заблокирован.

## v0.3.5 — Editor, Settings, localization
- Большие кнопки EDITOR (розовая) и SETTINGS (синяя) в шапке. EDITOR открывает выбранную запись; если запись не выбрана, покажет меню выбора файла. Ножницы в строках сохранены.
- SETTINGS — отдельный экран настроек в основном окне: язык, устройства, каналы, папка, WAV 16/24/32, запуск по звуку, монитор, громкость и лимитер. Частота отображается по устройству WASAPI, а не задаётся вручную. Для открытия настроек или редактора остановите запись/ожидание.
- EN/RU/DE/ZH (упрощённый китайский)/FR/ES/IT. Язык меняется сразу; по умолчанию английский. JSON-каталоги встроены в EXE и при запуске копируются в `%APPDATA%\AYA Recorder\lang` без перезаписи существующих файлов. Настройки → Language files открывает эту папку, Reload translations перечитывает текущий каталог. Технические сообщения ОС и аудиодрайверов, имена устройств и файлов не переводятся. Отображение шрифтов и размеры переводов на Windows требуют проверки.

## v0.3.6 — VST effect rack (experimental)
1. On the main header, click **+** and select a trusted VST folder. Multiple folders can be added; they are saved in native-settings.json.
2. Click **VST plugins** and choose a discovered VST2 x64 stereo effect. Scanning is recursive and does not execute plugin code. VST3 files/bundles are recognized by extension but cannot be loaded in this version. Ordinary DLLs without the VSTPluginMain export are excluded.
3. Confirm that you trust the selected DLL. It runs in the recorder's process; an incompatible plugin may hang or crash the program. Only VST2 x64 effects with two inputs, two outputs and float processReplacing are supported; no instruments, 32-bit bridge, shell plugin enumeration, plugin-native GUI or VST3 hosting.
4. Open **FX** to select an effect, change normalized parameters with the generic controls, bypass, move up or remove. Up to eight effects are processed top-to-bottom. The folder list persists; the loaded chain and plugin state are session-only. No automatic plugin loading at startup.
5. Audio route: raw source → Gain/EQ/balance → VST effects → final limiter → REC meters, FFT, recording and optional separate-output monitor. The raw sound trigger remains before processing. Same-output WASAPI loopback does not re-render effects into the captured endpoint, to prevent feedback. Plugin latency compensation and VST tails during no-packet loopback silence are not implemented. Changes to the chain/parameters are locked during recording or ON SOUND wait.

Windows native fixture test: `go test -run TestVST2NativeFixture -v` on Windows x64. `testdata/test_vst2.dll` is a tiny original stereo gain test fixture, not a production plugin. Its C source is included. Linux tests exercise static PE export discovery and portable DSP routing only; cross-built Windows integration test and EXE have not been executed on Windows.

## v0.3.7 — Wave Editor
- Choose a recording and open EDITOR. Zoom +/− (or wheel), Fit, arrow buttons and overview bar navigate the track. Time ruler click seeks; drag on the wave to select, or move start/end handles. Grid cycles OFF/TIME/BEATS. BPM is an estimate; use Detect BPM after editing or +/− to set manually (M).
- Play from cursor, Preview selection, Stop; Space toggles transport. Ctrl+C/X/V/Z/A/S: copy/cut/paste/undo/select all/apply. Clipboard is internal to the current editor. Keep range trims the working waveform; Save range exports only the selection. APPLY CHANGES exports the whole working waveform to a new _edit.wav (or numbered copy); original stays intact. Unsaved changes prompt on exit.
- Pitch Master: select part or all, set ±12 semitones, Apply pitch. Experimental granular DSP keeps length fixed, may color sound; not a VST mastering engine. Mix: set cursor via ruler, set gain, import mono/stereo WAV or mix clipboard. Imported clips are resampled to project rate using linear interpolation; overlap is summed into the working stereo waveform. Normalize explicitly if needed. Peak warning flags >0 dBFS; PCM export refuses clipping. Float32 can preserve over-range samples, but playback clamps them.
- Advanced editor supports up to 33,554,432 frames (about 11m39s at 48 kHz or 5m49s at 96 kHz); larger compatible stereo WAV uses old streaming trim. No independent persistent tracks or cross-session editing project. Original audio and preferences retained. Seven language catalogs updated. Windows runtime not tested in this environment.

## v0.3.8
Select audio in the advanced editor and press Delete or Backspace (or the Delete button). The selected range is removed and the remaining audio joins; the clipboard is preserved. Ctrl+Z reverses the action. Ctrl+A then Delete clears the working track; undo or paste before saving. Apply Changes still saves a separate copy. Streaming trim mode for large files is unchanged.

## Copyright / Контакты

© 2026 Label Babel · [t.me/labelbabel](https://t.me/labelbabel). Подпись в нижней панели студии и настроек открывает ссылку в браузере.
