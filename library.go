package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

type wavReader struct {
	f         *os.File
	format    Format
	remaining int64
}

func openWAVReader(path string) (*wavReader, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	info, e := f.Stat()
	if e != nil {
		return nil, e
	}
	size := info.Size()
	var h [12]byte
	if _, e = io.ReadFull(f, h[:]); e != nil {
		return nil, e
	}
	kind := string(h[:4])
	if (kind != "RIFF" && kind != "RF64") || string(h[8:]) != "WAVE" {
		return nil, fmt.Errorf("not a WAV file")
	}
	var format Format
	var dataSize uint64
	var haveDS bool
	for off := int64(12); off+8 <= size; {
		var c [8]byte
		if _, e = f.ReadAt(c[:], off); e != nil {
			return nil, e
		}
		n := uint64(binary.LittleEndian.Uint32(c[4:]))
		start := off + 8
		switch string(c[:4]) {
		case "ds64":
			if n < 28 || n > uint64(size-start) {
				return nil, fmt.Errorf("invalid RF64 header")
			}
			var d [28]byte
			if _, e = f.ReadAt(d[:], start); e != nil {
				return nil, e
			}
			dataSize = binary.LittleEndian.Uint64(d[8:])
			haveDS = true
		case "fmt ":
			if n < 16 || n > uint64(size-start) {
				return nil, fmt.Errorf("invalid WAV format")
			}
			var b [40]byte
			if _, e = f.ReadAt(b[:min(int(n), 40)], start); e != nil {
				return nil, e
			}
			tag := binary.LittleEndian.Uint16(b[:])
			if tag == 0xfffe {
				if n < 40 || binary.LittleEndian.Uint16(b[16:]) < 22 {
					return nil, fmt.Errorf("invalid extensible WAV")
				}
				tag = binary.LittleEndian.Uint16(b[24:])
			}
			format = Format{Rate: int(binary.LittleEndian.Uint32(b[4:])), Channels: int(binary.LittleEndian.Uint16(b[2:])), Bits: int(binary.LittleEndian.Uint16(b[14:])), Block: int(binary.LittleEndian.Uint16(b[12:])), Float: tag == 3}
			if (tag != 1 && tag != 3) || format.Rate < 8000 || format.Rate > 384000 || format.Channels < 1 || format.Channels > 32 || format.Block != format.Channels*format.Bits/8 || (format.Float && format.Bits != 32) || (!format.Float && format.Bits != 16 && format.Bits != 24 && format.Bits != 32) {
				return nil, fmt.Errorf("unsupported WAV format")
			}
		case "data":
			if kind == "RF64" && n == 0xffffffff {
				if !haveDS {
					return nil, fmt.Errorf("missing RF64 data size")
				}
				n = dataSize
			}
			if format.Block == 0 || n > uint64(size-start) || n%uint64(format.Block) != 0 {
				return nil, fmt.Errorf("invalid or truncated WAV data")
			}
			if _, e = f.Seek(start, io.SeekStart); e != nil {
				return nil, e
			}
			ok = true
			return &wavReader{f, format, int64(n)}, nil
		}
		if n > uint64(size-start) {
			return nil, fmt.Errorf("truncated WAV chunk")
		}
		off = start + int64(n) + int64(n%2)
	}
	return nil, fmt.Errorf("missing WAV data")
}
func (r *wavReader) read(frames int) ([]float32, error) {
	if r.remaining == 0 {
		return nil, io.EOF
	}
	if frames <= 0 {
		return nil, fmt.Errorf("invalid frame count")
	}
	n := int(min(int64(frames), r.remaining/int64(r.format.Block)))
	b := make([]byte, n*r.format.Block)
	if _, e := io.ReadFull(r.f, b); e != nil {
		return nil, e
	}
	r.remaining -= int64(len(b))
	return decode(b, r.format, n, 0, false), nil
}
func (r *wavReader) close() { r.f.Close() }

func renameTarget(path, name string) (string, error) {
	name = strings.TrimSpace(name)
	if strings.EqualFold(filepath.Ext(name), ".wav") {
		name = name[:len(name)-4]
	}
	if name == "" || name == "." || name == ".." || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || strings.ContainsAny(name, `<>:"/\|?*`) || strings.EqualFold(filepath.Ext(name), ".mp3") || strings.EqualFold(filepath.Ext(name), ".flac") || len(utf16.Encode([]rune(name))) > 240 {
		return "", fmt.Errorf("invalid WAV file name")
	}
	for _, r := range name {
		if r < 32 {
			return "", fmt.Errorf("invalid file name")
		}
	}
	base := strings.ToUpper(strings.TrimRight(strings.SplitN(name, ".", 2)[0], " "))
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || base == "CONIN$" || base == "CONOUT$" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') || strings.HasPrefix(base, "COM") && strings.Contains("¹²³", strings.TrimPrefix(base, "COM")) && len([]rune(base)) == 4 || strings.HasPrefix(base, "LPT") && strings.Contains("¹²³", strings.TrimPrefix(base, "LPT")) && len([]rune(base)) == 4 {
		return "", fmt.Errorf("reserved Windows file name")
	}
	return filepath.Join(filepath.Dir(path), name+filepath.Ext(path)), nil
}
