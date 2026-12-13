package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// VST2 64-bit AEffect ABI. Stereo in/out, float32 replacing effects only.
type vstEffect struct {
	Magic                                                int32
	Dispatcher, Process, SetParameter, GetParameter      uintptr
	NumPrograms, NumParams, NumInputs, NumOutputs, Flags int32
	Reserved1, Reserved2                                 uintptr
	InitialDelay, RealQualities, OffQualities            int32
	IORatio                                              float32
	Object, User                                         uintptr
	UniqueID, Version                                    int32
	ProcessReplacing, ProcessDoubleReplacing             uintptr
	Future                                               [56]byte
}

const vstBlock = 1024

var _ [120 - int(unsafe.Offsetof(vstEffect{}.ProcessReplacing))]byte
var _ [int(unsafe.Offsetof(vstEffect{}.ProcessReplacing)) - 120]byte
var _ [192 - int(unsafe.Sizeof(vstEffect{}))]byte
var _ [int(unsafe.Sizeof(vstEffect{})) - 192]byte

var vstHostRate atomic.Int32
var vstCallback = syscall.NewCallback(func(effect, opcode, index, value, ptr, opt uintptr) uintptr {
	switch opcode {
	case 1:
		return 2400 // audioMasterVersion
	case 16:
		return uintptr(vstHostRate.Load())
	case 17:
		return vstBlock
	case 23:
		return 2 // realtime process level
	case 24:
		return 1 // automation off
	case 32, 33: // host vendor/product strings (64-byte destination by ABI)
		if ptr != 0 {
			copy(unsafe.Slice((*byte)(unsafe.Pointer(ptr)), 64), []byte("AYA Recorder\x00"))
			return 1
		}
	case 34:
		return 360
	}
	return 0
})
var vstKernel = syscall.NewLazyDLL("kernel32.dll")
var vstLoad = vstKernel.NewProc("LoadLibraryExW")
var vstFree = vstKernel.NewProc("FreeLibrary")

type vst2 struct {
	module, effect, dispatcher, replacing uintptr
	rate                                  int
	in, out                               [2][vstBlock]float32
	ip, op                                [2]uintptr
}

func (v *vst2) dispatch(code int, index int, value, ptr uintptr, opt float32) uintptr {
	r, _, _ := syscall.SyscallN(v.dispatcher, v.effect, uintptr(code), uintptr(index), value, ptr, uintptr(math.Float32bits(opt)))
	return r
}
func openVST2(path string, rate int) (*vst2, error) {
	if !hasVST2Export(path) {
		return nil, fmt.Errorf("not a supported VST2 x64 DLL")
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	p := wide(full)
	mod, _, er := vstLoad.Call(uintptr(unsafe.Pointer(p)), 0, 0x1100)
	runtime.KeepAlive(p)
	if mod == 0 {
		return nil, fmt.Errorf("VST DLL: %w", er)
	}
	cleanup := true
	defer func() {
		if cleanup {
			vstFree.Call(mod)
		}
	}()
	main, err := syscall.GetProcAddress(syscall.Handle(mod), "VSTPluginMain")
	if err != nil {
		return nil, err
	}
	vstHostRate.Store(int32(rate))
	eff, _, _ := syscall.SyscallN(main, vstCallback)
	if eff == 0 {
		return nil, fmt.Errorf("VST entry returned NULL")
	}
	a := (*vstEffect)(unsafe.Pointer(eff))
	if a.Magic != 0x56737450 || a.Dispatcher == 0 {
		return nil, fmt.Errorf("invalid VST effect")
	}
	v := &vst2{module: mod, effect: eff, dispatcher: a.Dispatcher, replacing: a.ProcessReplacing}
	v.dispatch(0, 0, 0, 0, 0) // effOpen
	if a.NumInputs != 2 || a.NumOutputs != 2 || a.Flags&(1<<8) != 0 || a.Flags&(1<<4) == 0 || a.ProcessReplacing == 0 {
		v.dispatch(1, 0, 0, 0, 0)
		return nil, fmt.Errorf("only stereo 2-in/2-out VST2 effects with processReplacing are supported")
	}
	v.configure(rate)
	cleanup = false
	return v, nil
}
func (v *vst2) configure(rate int) {
	if v.rate == rate {
		return
	}
	if v.rate != 0 {
		v.dispatch(72, 0, 0, 0, 0)
		v.dispatch(12, 0, 0, 0, 0)
	}
	vstHostRate.Store(int32(rate))
	v.dispatch(10, 0, 0, 0, float32(rate))
	v.dispatch(11, 0, vstBlock, 0, 0)
	v.dispatch(12, 0, 1, 0, 0)
	v.dispatch(71, 0, 0, 0, 0)
	v.rate = rate
}
func (v *vst2) close() {
	if v.effect == 0 {
		return
	}
	v.dispatch(72, 0, 0, 0, 0)
	v.dispatch(12, 0, 0, 0, 0)
	v.dispatch(1, 0, 0, 0, 0)
	v.effect = 0
	vstFree.Call(v.module)
}
func (v *vst2) process(data []float32) {
	a := (*vstEffect)(unsafe.Pointer(v.effect))
	if a.NumInputs != 2 || a.NumOutputs != 2 {
		return
	}
	for i := 0; i+1 < len(data); {
		n := min(vstBlock, (len(data)-i)/2)
		for j := 0; j < n; j++ {
			v.in[0][j] = data[i+j*2]
			v.in[1][j] = data[i+j*2+1]
			v.out[0][j] = 0
			v.out[1][j] = 0
		}
		for c := 0; c < 2; c++ {
			v.ip[c] = uintptr(unsafe.Pointer(&v.in[c][0]))
			v.op[c] = uintptr(unsafe.Pointer(&v.out[c][0]))
		}
		syscall.SyscallN(v.replacing, v.effect, uintptr(unsafe.Pointer(&v.ip[0])), uintptr(unsafe.Pointer(&v.op[0])), uintptr(n))
		runtime.KeepAlive(v)
		for j := 0; j < n; j++ {
			data[i+j*2] = v.out[0][j]
			data[i+j*2+1] = v.out[1][j]
		}
		i += 2 * n
	}
}

func (v *vst2) parameters(start int) ([]fxParam, int) {
	a := (*vstEffect)(unsafe.Pointer(v.effect))
	total := max(0, min(4096, int(a.NumParams)))
	if a.GetParameter == 0 || a.SetParameter == 0 {
		return nil, 0
	}
	var result []fxParam
	for i := max(0, start); i < min(start+8, total); i++ {
		getText := func(code int) string {
			var buf [256]byte
			v.dispatch(code, i, 0, uintptr(unsafe.Pointer(&buf[0])), 0)
			runtime.KeepAlive(&buf)
			n := 0
			for n < len(buf) && buf[n] != 0 {
				n++
			}
			return strings.ToValidUTF8(string(buf[:n]), "?")
		}
		_, bits, _ := syscall.SyscallN(a.GetParameter, v.effect, uintptr(i))
		value := math.Float32frombits(uint32(bits))
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			value = 0
		}
		name := getText(8)
		if name == "" {
			name = fmt.Sprintf("#%d", i+1)
		}
		display := strings.TrimSpace(getText(7) + " " + getText(6))
		result = append(result, fxParam{i, name, display, max(0, min(1, value))})
	}
	return result, total
}
func (v *vst2) setParam(index int, value float32) {
	a := (*vstEffect)(unsafe.Pointer(v.effect))
	if a.SetParameter != 0 && index >= 0 && index < int(a.NumParams) {
		syscall.SyscallN(a.SetParameter, v.effect, uintptr(index), uintptr(math.Float32bits(max(0, min(1, value)))))
	}
}
