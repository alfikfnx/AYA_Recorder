package main

import (
	"debug/pe"
	"encoding/binary"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type vstEntry struct {
	Path, Name, Kind string
	Loadable         bool
}

func addVSTFolder(folders []string, dir string) []string {
	dir = filepath.Clean(dir)
	for _, f := range folders {
		if strings.EqualFold(filepath.Clean(f), dir) {
			return folders
		}
	}
	return append(folders, dir)
}

// Inspect exports without executing any DLL. Only explicitly selected plugins are loaded.
func hasVST2Export(path string) bool {
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	p, e := pe.NewFile(f)
	if e != nil {
		return false
	}
	defer p.Close()
	h, ok := p.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || p.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || p.Characteristics&0x2000 == 0 || h.NumberOfRvaAndSizes < 1 {
		return false
	}
	read := func(rva uint32, b []byte) bool {
		for _, s := range p.Sections {
			if rva >= s.VirtualAddress {
				off := uint64(rva) - uint64(s.VirtualAddress)
				if off+uint64(len(b)) <= uint64(s.Size) {
					_, e := f.ReadAt(b, int64(s.Offset)+int64(off))
					return e == nil
				}
			}
		}
		return false
	}
	var ed [40]byte
	if h.DataDirectory[0].VirtualAddress == 0 || !read(h.DataDirectory[0].VirtualAddress, ed[:]) {
		return false
	}
	count, base := binary.LittleEndian.Uint32(ed[24:]), binary.LittleEndian.Uint32(ed[32:])
	if count > 65536 {
		return false
	}
	for i := uint32(0); i < count; i++ {
		var b [4]byte
		if uint64(base)+uint64(i)*4 > math.MaxUint32 || !read(base+i*4, b[:]) {
			return false
		}
		addr := binary.LittleEndian.Uint32(b[:])
		var name [14]byte
		if read(addr, name[:]) && string(name[:]) == "VSTPluginMain\x00" {
			return true
		}
	}
	return false
}
func scanVST(folders []string) []vstEntry {
	var out []vstEntry
	seen := map[string]bool{}
	for _, root := range folders {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			key := strings.ToLower(filepath.Clean(path))
			if ext == ".vst3" {
				if !seen[key] {
					seen[key] = true
					out = append(out, vstEntry{path, strings.TrimSuffix(d.Name(), filepath.Ext(path)), "VST3", false})
				}
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.IsDir() && ext == ".dll" && !seen[key] && hasVST2Export(path) {
				seen[key] = true
				out = append(out, vstEntry{path, strings.TrimSuffix(d.Name(), filepath.Ext(path)), "VST2 x64", true})
			}
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name+out[i].Path) < strings.ToLower(out[j].Name+out[j].Path)
	})
	return out
}

type fxProcessor interface {
	process([]float32)
	close()
	configure(int)
}
type fxSlot struct {
	ID        int
	Name      string
	Bypass    bool
	Processor fxProcessor
}
type fxInfo struct {
	ID     int
	Name   string
	Bypass bool
}

func processFX(chain []fxSlot, data []float32) {
	for _, s := range chain {
		if !s.Bypass {
			s.Processor.process(data)
			for i, x := range data {
				if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
					data[i] = 0
				}
			}
		}
	}
}
func fxInfos(chain []fxSlot) []fxInfo {
	out := make([]fxInfo, 0, len(chain))
	for _, s := range chain {
		out = append(out, fxInfo{s.ID, s.Name, s.Bypass})
	}
	return out
}
func fxIndex(chain []fxSlot, id int) int {
	for i, s := range chain {
		if s.ID == id {
			return i
		}
	}
	return -1
}

type fxParam struct {
	Index         int
	Name, Display string
	Value         float32
}
