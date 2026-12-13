package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var ole = syscall.NewLazyDLL("ole32.dll")
var coInit = ole.NewProc("CoInitializeEx")
var coUninit = ole.NewProc("CoUninitialize")
var coCreate = ole.NewProc("CoCreateInstance")
var coFree = ole.NewProc("CoTaskMemFree")
var pvClear = ole.NewProc("PropVariantClear")

type GUID struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var clsEnum = GUID{0xbcde0395, 0xe52f, 0x467c, [8]byte{0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}}
var iidEnum = GUID{0xa95664d2, 0x9614, 0x4f35, [8]byte{0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}}
var iidAudio = GUID{0x1cb9ad4c, 0xdbfa, 0x4c32, [8]byte{0xb1, 0x78, 0xc2, 0xf5, 0x68, 0xa7, 0x03, 0xb2}}
var iidCapture = GUID{0xc8adbd64, 0xe71e, 0x48a0, [8]byte{0xa4, 0xde, 0x18, 0x5c, 0x39, 0x5c, 0xd3, 0x17}}
var iidRender = GUID{0xf294acfc, 0x3146, 0x4483, [8]byte{0xa7, 0xbf, 0xad, 0xdc, 0xa7, 0xc2, 0x60, 0xe2}}

type propertyKey struct {
	G   GUID
	PID uint32
}

var friendly = propertyKey{GUID{0xa45c254e, 0xdf1c, 0x4efd, [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}}, 14}

//go:uintptrescapes
func com(o uintptr, i int, args ...uintptr) uintptr {
	v := *(*uintptr)(unsafe.Pointer(o))
	f := *(*uintptr)(unsafe.Pointer(v + uintptr(i)*unsafe.Sizeof(o)))
	r, _, _ := syscall.SyscallN(f, append([]uintptr{o}, args...)...)
	return r
}
func fail(hr uintptr) bool             { return int32(hr) < 0 }
func hrErr(s string, hr uintptr) error { return fmt.Errorf("%s: 0x%08X", s, uint32(hr)) }
func release(o uintptr) {
	if o != 0 {
		com(o, 2)
	}
}
func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func utf(p uintptr) string {
	if p == 0 {
		return ""
	}
	a := []uint16{}
	for i := 0; i < 32768; i++ {
		v := *(*uint16)(unsafe.Pointer(p + uintptr(i*2)))
		if v == 0 {
			break
		}
		a = append(a, v)
	}
	return syscall.UTF16ToString(a)
}

type Device struct {
	ID, Name string
	Loop     bool
}

func enumerator() (uintptr, error) {
	var en uintptr
	r, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&clsEnum)), 0, 23, uintptr(unsafe.Pointer(&iidEnum)), uintptr(unsafe.Pointer(&en)))
	if fail(r) {
		return 0, hrErr("MMDeviceEnumerator", r)
	}
	return en, nil
}
func listDevices() ([]Device, error) {
	en, e := enumerator()
	if e != nil {
		return nil, e
	}
	defer release(en)
	var result []Device
	for _, flow := range []uintptr{0, 1} {
		var coll uintptr
		r := com(en, 3, flow, 1, uintptr(unsafe.Pointer(&coll)))
		if fail(r) {
			continue
		}
		var count uint32
		com(coll, 3, uintptr(unsafe.Pointer(&count)))
		for i := uint32(0); i < count; i++ {
			var dev uintptr
			if fail(com(coll, 4, uintptr(i), uintptr(unsafe.Pointer(&dev)))) {
				continue
			}
			var id uintptr
			var name string
			if !fail(com(dev, 5, uintptr(unsafe.Pointer(&id)))) {
				var store uintptr
				if !fail(com(dev, 4, 0, uintptr(unsafe.Pointer(&store)))) {
					var pv [24]byte
					if !fail(com(store, 5, uintptr(unsafe.Pointer(&friendly)), uintptr(unsafe.Pointer(&pv)))) {
						if binary.LittleEndian.Uint16(pv[:]) == 31 {
							name = utf(*(*uintptr)(unsafe.Pointer(&pv[8])))
						}
						pvClear.Call(uintptr(unsafe.Pointer(&pv)))
					}
					release(store)
				}
				if name == "" {
					name = "Audio device"
				}
				result = append(result, Device{utf(id), name, flow == 0})
				coFree.Call(id)
			}
			release(dev)
		}
		release(coll)
	}
	return result, nil
}

func parseFormat(p uintptr) (Format, error) {
	b := unsafe.Slice((*byte)(unsafe.Pointer(p)), 18)
	tag := binary.LittleEndian.Uint16(b)
	f := Format{Rate: int(binary.LittleEndian.Uint32(b[4:])), Channels: int(binary.LittleEndian.Uint16(b[2:])), Bits: int(binary.LittleEndian.Uint16(b[14:])), Block: int(binary.LittleEndian.Uint16(b[12:])), Float: tag == 3}
	if tag == 0xfffe {
		if binary.LittleEndian.Uint16(b[16:]) < 22 {
			return f, fmt.Errorf("invalid extensible audio format")
		}
		b = unsafe.Slice((*byte)(unsafe.Pointer(p)), 40)
		tag = uint16(binary.LittleEndian.Uint32(b[24:]))
		f.Float = tag == 3
	}
	if (tag != 1 && tag != 3) || f.Channels < 1 || f.Rate < 8000 || f.Block != f.Channels*f.Bits/8 || (f.Float && f.Bits != 32) || (!f.Float && f.Bits != 16 && f.Bits != 24 && f.Bits != 32) {
		return f, fmt.Errorf("unsupported audio format: %+v", f)
	}
	return f, nil
}

type capture struct {
	client, service uintptr
	format          Format
	loop            bool
}

func openCapture(d Device) (*capture, error) {
	en, e := enumerator()
	if e != nil {
		return nil, e
	}
	defer release(en)
	var dev, ac, mix, cap uintptr
	id := wide(d.ID)
	r := com(en, 5, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&dev)))
	runtime.KeepAlive(id)
	if fail(r) {
		return nil, hrErr("GetDevice", r)
	}
	defer release(dev)
	r = com(dev, 3, uintptr(unsafe.Pointer(&iidAudio)), 23, 0, uintptr(unsafe.Pointer(&ac)))
	if fail(r) {
		return nil, hrErr("Activate", r)
	}
	ok := false
	defer func() {
		if !ok {
			release(cap)
			release(ac)
		}
	}()
	r = com(ac, 8, uintptr(unsafe.Pointer(&mix)))
	if fail(r) {
		return nil, hrErr("GetMixFormat", r)
	}
	defer coFree.Call(mix)
	f, e := parseFormat(mix)
	if e != nil {
		return nil, e
	}
	flags := uintptr(0)
	if d.Loop {
		flags = 0x20000
	}
	r = com(ac, 3, 0, flags, 2000000, 0, mix, 0)
	if fail(r) {
		return nil, hrErr("Initialize WASAPI", r)
	}
	r = com(ac, 14, uintptr(unsafe.Pointer(&iidCapture)), uintptr(unsafe.Pointer(&cap)))
	if fail(r) {
		return nil, hrErr("GetService capture", r)
	}
	r = com(ac, 10)
	if fail(r) {
		return nil, hrErr("Start WASAPI", r)
	}
	ok = true
	return &capture{ac, cap, f, d.Loop}, nil
}
func (c *capture) close() { com(c.client, 11); release(c.service); release(c.client) }
func (c *capture) read(pair int) ([]float32, uint32, error) {
	var n uint32
	r := com(c.service, 5, uintptr(unsafe.Pointer(&n)))
	if fail(r) {
		return nil, 0, hrErr("GetNextPacketSize", r)
	}
	if n == 0 {
		return nil, 0, nil
	}
	var p uintptr
	var flags uint32
	var pos, qpc uint64
	r = com(c.service, 3, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&qpc)))
	if fail(r) {
		return nil, 0, hrErr("GetBuffer", r)
	}
	if n == 0 {
		return nil, 0, nil
	}
	var b []byte
	if flags&2 == 0 && p != 0 {
		b = unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n)*c.format.Block)
	}
	samples := decode(b, c.format, int(n), pair, flags&2 != 0 || p == 0)
	r = com(c.service, 4, uintptr(n))
	if fail(r) {
		return nil, 0, hrErr("ReleaseBuffer", r)
	}
	return samples, flags, nil
}

type renderer struct {
	client, service uintptr
	size            uint32
	queue           []float32
	rate            int
}

func openRender(id string, rate int) (*renderer, error) {
	en, e := enumerator()
	if e != nil {
		return nil, e
	}
	defer release(en)
	var dev, ac, svc uintptr
	u := wide(id)
	r := com(en, 5, uintptr(unsafe.Pointer(u)), uintptr(unsafe.Pointer(&dev)))
	runtime.KeepAlive(u)
	if fail(r) {
		return nil, hrErr("Monitor GetDevice", r)
	}
	defer release(dev)
	r = com(dev, 3, uintptr(unsafe.Pointer(&iidAudio)), 23, 0, uintptr(unsafe.Pointer(&ac)))
	if fail(r) {
		return nil, hrErr("Monitor Activate", r)
	}
	ok := false
	defer func() {
		if !ok {
			release(svc)
			release(ac)
		}
	}()
	var b [18]byte
	binary.LittleEndian.PutUint16(b[:], 3)
	binary.LittleEndian.PutUint16(b[2:], 2)
	binary.LittleEndian.PutUint32(b[4:], uint32(rate))
	binary.LittleEndian.PutUint32(b[8:], uint32(rate*8))
	binary.LittleEndian.PutUint16(b[12:], 8)
	binary.LittleEndian.PutUint16(b[14:], 32)
	r = com(ac, 3, 0, 0x88000000, 1000000, 0, uintptr(unsafe.Pointer(&b)), 0)
	if fail(r) {
		return nil, hrErr("Monitor Initialize", r)
	}
	var size uint32
	r = com(ac, 4, uintptr(unsafe.Pointer(&size)))
	if fail(r) {
		return nil, hrErr("Monitor GetBufferSize", r)
	}
	r = com(ac, 14, uintptr(unsafe.Pointer(&iidRender)), uintptr(unsafe.Pointer(&svc)))
	if fail(r) {
		return nil, hrErr("Monitor GetService", r)
	}
	r = com(ac, 10)
	if fail(r) {
		return nil, hrErr("Monitor Start", r)
	}
	ok = true
	return &renderer{client: ac, service: svc, size: size, rate: rate}, nil
}
func (r *renderer) close() { com(r.client, 11); release(r.service); release(r.client) }
func (r *renderer) push(s []float32, vol float64) error {
	r.queue = append(r.queue, s...)
	if len(r.queue) > int(r.size)*4 {
		r.queue = append(r.queue[:0], r.queue[len(r.queue)-int(r.size)*2:]...)
	}
	var padding uint32
	hr := com(r.client, 6, uintptr(unsafe.Pointer(&padding)))
	if fail(hr) {
		return hrErr("Monitor padding", hr)
	}
	n := min(int(r.size-padding), len(r.queue)/2)
	if n <= 0 {
		return nil
	}
	var p uintptr
	hr = com(r.service, 3, uintptr(n), uintptr(unsafe.Pointer(&p)))
	if fail(hr) {
		return hrErr("Monitor GetBuffer", hr)
	}
	b := unsafe.Slice((*float32)(unsafe.Pointer(p)), n*2)
	g := math.Pow(10, vol/20)
	for i := range b {
		b[i] = float32(math.Max(-1, math.Min(1, float64(r.queue[i])*g)))
	}
	hr = com(r.service, 4, uintptr(n), 0)
	r.queue = append(r.queue[:0], r.queue[n*2:]...)
	if fail(hr) {
		return hrErr("Monitor ReleaseBuffer", hr)
	}
	return nil
}

type Snapshot struct {
	SourceVersion, RecordVersion           int
	Devices                                []Device
	Active, Recording, Paused              bool
	WaitingForSound                        bool
	Rate, Channels                         int
	In, Out                                [2]float64
	Spectrum                               [bands]float64
	Path, Status, MonitorStatus            string
	Frames, Bytes                          int64
	Discontinuities                        int
	FX                                     []fxInfo
	FXStatus                               string
	FXVersion                              int
	FXSelected, FXParamStart, FXParamTotal int
	FXParams                               []fxParam
}
type Command struct {
	Kind                       string
	Device                     Device
	Folder, Output             string
	Bits, Pair                 int
	WaitForSound               bool
	FXPath                     string
	FXID                       int
	FXParamStart, FXParamIndex int
	FXValue                    float32
	P                          Params
}
type Engine struct {
	mu   sync.Mutex
	s    Snapshot
	cmd  chan Command
	done chan struct{}
}

func newEngine() *Engine {
	e := &Engine{cmd: make(chan Command, 128), done: make(chan struct{})}
	go e.run()
	return e
}
func (e *Engine) snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.s
	s.Devices = append([]Device(nil), s.Devices...)
	s.FX = append([]fxInfo(nil), s.FX...)
	s.FXParams = append([]fxParam(nil), s.FXParams...)
	return s
}
func (e *Engine) update(f func(*Snapshot)) { e.mu.Lock(); f(&e.s); e.mu.Unlock() }
func (e *Engine) send(c Command)           { e.cmd <- c }
func (e *Engine) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(e.done)
	r, _, _ := coInit.Call(0, 0)
	if fail(r) {
		e.update(func(s *Snapshot) { s.Status = hrErr("COM", r).Error() })
		return
	}
	defer coUninit.Call()
	var c *capture
	var rend *renderer
	var w *WAV
	var device Device
	var dsp DSP
	var a Analyzer
	var p Params
	var pair int
	var output string
	var recordFolder string
	var recordBits int
	var paused bool
	var waitingForSound bool
	var soundTrigger *SoundTrigger
	var preRoll *PreRollBuffer
	var lastPacket, lastFFT, lastHeader, recStart time.Time
	var lastErr string
	var chain []fxSlot
	nextFX := 0
	defer func() {
		for i := len(chain) - 1; i >= 0; i-- {
			chain[i].Processor.close()
		}
	}()
	publishParams := func(id, start int) {
		var params []fxParam
		total := 0
		if i := fxIndex(chain, id); i >= 0 {
			params, total = chain[i].Processor.(*vst2).parameters(start)
		} else {
			id = 0
			start = 0
		}
		e.update(func(s *Snapshot) {
			s.FXSelected = id
			s.FXParamStart = start
			s.FXParamTotal = total
			s.FXParams = params
		})
	}
	publishFX := func(status string) {
		e.update(func(s *Snapshot) { s.FX = fxInfos(chain); s.FXStatus = status; s.FXVersion++ })
	}
	closeRec := func() {
		wasWaiting := waitingForSound
		waitingForSound = false
		soundTrigger = nil
		preRoll = nil
		if w != nil {
			err := w.close()
			w = nil
			e.update(func(s *Snapshot) {
				s.Recording = false
				s.Paused = false
				s.WaitingForSound = false
				if err != nil {
					s.Status = err.Error()
				} else {
					s.Status = "Recording saved"
				}
			})
		} else if wasWaiting {
			e.update(func(s *Snapshot) {
				s.Recording = false
				s.Paused = false
				s.WaitingForSound = false
				s.Status = "Waiting cancelled"
			})
		}
	}
	closeRend := func() {
		if rend != nil {
			rend.close()
			rend = nil
		}
	}
	openMonitor := func() {
		closeRend()
		if !p.Monitor || c == nil || output == "" {
			e.update(func(s *Snapshot) { s.MonitorStatus = "Monitoring off" })
			return
		}
		if device.Loop && strings.EqualFold(device.ID, output) {
			e.update(func(s *Snapshot) { s.MonitorStatus = "Same output: direct playback, no feedback" })
			return
		}
		var err error
		rend, err = openRender(output, c.format.Rate)
		e.update(func(s *Snapshot) {
			if err != nil {
				s.MonitorStatus = err.Error()
			} else {
				s.MonitorStatus = "Monitoring active"
			}
		})
	}
	closeCap := func() {
		closeRend()
		if c != nil {
			c.close()
			c = nil
		}
		e.update(func(s *Snapshot) {
			s.Active = false
			s.WaitingForSound = false
			s.In = [2]float64{}
			s.Out = [2]float64{}
			for i := range s.Spectrum {
				s.Spectrum[i] = -120
			}
		})
	}
	defer closeCap()
	defer closeRec()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	refresh := func() {
		ds, err := listDevices()
		e.update(func(s *Snapshot) {
			s.Devices = ds
			if err != nil {
				s.Status = err.Error()
			} else if len(ds) == 0 {
				s.Status = "No active audio devices"
			}
		})
	}
	refresh()
	for {
		select {
		case cmd := <-e.cmd:
			switch cmd.Kind {
			case "quit":
				return
			case "refresh":
				refresh()
			case "source":
				if w != nil {
					continue
				}
				if waitingForSound {
					closeRec()
				}
				closeCap()
				device = cmd.Device
				pair = cmd.Pair
				var err error
				c, err = openCapture(device)
				dsp = DSP{}
				a = Analyzer{}
				lastPacket = time.Now()
				e.update(func(s *Snapshot) {
					if err != nil {
						s.Status = err.Error()
						s.Rate = 0
						s.Channels = 0
					} else {
						s.Active = true
						s.Rate = c.format.Rate
						s.Channels = c.format.Channels
						s.Status = "Capture ready: " + device.Name
					}
					s.SourceVersion++
				})
				if c != nil {
					for _, fx := range chain {
						fx.Processor.configure(c.format.Rate)
					}
				}
				openMonitor()
			case "params":
				old := p.Monitor
				p = cmd.P
				if old != p.Monitor {
					openMonitor()
				}
			case "output":
				output = cmd.Output
				openMonitor()
			case "pair":
				if w == nil {
					pair = cmd.Pair
				}
			case "fxParams", "fxSet":
				if w != nil || waitingForSound {
					publishFX("Stop recording / waiting before changing VST")
					continue
				}
				if i := fxIndex(chain, cmd.FXID); i >= 0 {
					if cmd.Kind == "fxSet" {
						chain[i].Processor.(*vst2).setParam(cmd.FXParamIndex, cmd.FXValue)
					}
					publishParams(cmd.FXID, cmd.FXParamStart)
					publishFX("")
				} else {
					publishFX("Select an effect to change its parameters")
				}
			case "fxAdd", "fxBypass", "fxRemove", "fxUp":
				if w != nil || waitingForSound {
					publishFX("Stop recording / waiting before changing VST")
					continue
				}
				if cmd.Kind == "fxAdd" {
					if c == nil {
						publishFX("Select an active audio source first")
						continue
					}
					if len(chain) >= 8 {
						publishFX("VST chain limit: 8")
						continue
					}
					fx, err := openVST2(cmd.FXPath, c.format.Rate)
					if err != nil {
						publishFX(err.Error())
						continue
					}
					nextFX++
					chain = append(chain, fxSlot{ID: nextFX, Name: filepath.Base(cmd.FXPath), Processor: fx})
					publishParams(nextFX, 0)
					publishFX("VST loaded")
				} else if i := fxIndex(chain, cmd.FXID); i >= 0 {
					switch cmd.Kind {
					case "fxBypass":
						chain[i].Bypass = !chain[i].Bypass
					case "fxRemove":
						chain[i].Processor.close()
						chain = append(chain[:i], chain[i+1:]...)
						if e.snapshot().FXSelected == cmd.FXID {
							publishParams(0, 0)
						}
					case "fxUp":
						if i > 0 {
							chain[i], chain[i-1] = chain[i-1], chain[i]
						}
					}
					publishFX("VST chain updated")
				} else {
					publishFX("VST chain updated")
				}
			case "record":
				func() {
					defer e.update(func(s *Snapshot) { s.RecordVersion++ })
					if c == nil || w != nil || waitingForSound {
						return
					}
					recordFolder = cmd.Folder
					recordBits = cmd.Bits
					paused = false
					recStart = time.Now()
					lastHeader = recStart
					if cmd.WaitForSound {
						waitingForSound = true
						soundTrigger = NewSoundTrigger(c.format.Rate)
						preRoll = NewPreRollBuffer(c.format.Rate, soundPreRollMS)
						e.update(func(s *Snapshot) {
							s.WaitingForSound = true
							s.Recording = false
							s.Paused = false
							s.Frames = 0
							s.Bytes = 0
							s.Discontinuities = 0
							s.Status = fmt.Sprintf("Waiting for sound: %.0f dBFS", soundTriggerThresholdDBFS)
						})
						return
					}
					var err error
					w, err = newWAV(cmd.Folder, c.format.Rate, cmd.Bits)
					e.update(func(s *Snapshot) {
						if err != nil {
							s.Status = err.Error()
						} else {
							s.Path = w.path
							s.Recording = true
							s.WaitingForSound = false
							s.Paused = false
							s.Frames = 0
							s.Bytes = 0
							s.Discontinuities = 0
							s.Status = "Recording"
						}
					})

				}()
			case "pause":
				if w != nil {
					paused = !paused
					recStart = time.Now()
					e.update(func(s *Snapshot) { s.Paused = paused })
				}
			case "stop":
				closeRec()
			}
		case now := <-ticker.C:
			if c == nil {
				continue
			}
			var peakIn, peakOut [2]float64
			got := false
			dsp.set(c.format.Rate, p)
			for j := 0; j < 100; j++ {
				data, flags, err := c.read(pair)
				if err != nil {
					closeRec()
					closeCap()
					e.update(func(s *Snapshot) { s.Status = err.Error() })
					break
				}
				if len(data) == 0 {
					break
				}
				got = true
				lastPacket = now
				triggered := waitingForSound && soundTrigger != nil && soundTrigger.Update(data)
				in := dsp.preFX(data)
				processFX(chain, data)
				out := dsp.postFX(data)
				for k := 0; k < 2; k++ {
					peakIn[k] = math.Max(peakIn[k], in[k])
					peakOut[k] = math.Max(peakOut[k], out[k])
				}
				a.push(data)
				if flags&1 != 0 && (w != nil || waitingForSound) {
					e.update(func(s *Snapshot) { s.Discontinuities++ })
				}
				if rend != nil {
					if er := rend.push(data, p.Volume); er != nil {
						lastErr = er.Error()
						closeRend()
						e.update(func(s *Snapshot) { s.MonitorStatus = lastErr })
					}
				}
				startedNow := false
				if waitingForSound && !paused {
					preRoll.Push(data)
					if triggered {
						var openErr error
						w, openErr = newWAV(recordFolder, c.format.Rate, recordBits)
						if openErr == nil {
							openErr = w.write(preRoll.Samples())
						}
						waitingForSound = false
						soundTrigger = nil
						preRoll = nil
						if openErr != nil {
							if w != nil {
								failedPath := w.path
								_ = w.close()
								_ = os.Remove(failedPath)
								w = nil
							}
							e.update(func(s *Snapshot) {
								s.WaitingForSound = false
								s.Recording = false
								s.Status = openErr.Error()
							})
						} else {
							startedNow = true
							e.update(func(s *Snapshot) {
								s.Path = w.path
								s.WaitingForSound = false
								s.Recording = true
								s.Paused = false
								s.Status = "Sound detected — recording"
							})
						}
					}
				}
				if w != nil && !paused && !startedNow {
					if err = w.write(data); err != nil {
						closeRec()
						e.update(func(s *Snapshot) { s.Status = err.Error() })
					}
				}
			}
			if c == nil {
				continue
			}
			if got {
				e.update(func(s *Snapshot) { s.In = peakIn; s.Out = peakOut })
			} else if now.Sub(lastPacket) > 150*time.Millisecond {
				e.update(func(s *Snapshot) { s.In = [2]float64{}; s.Out = [2]float64{} })
				a = Analyzer{}
				if w != nil && !paused && c.loop { // loopback can stop producing packets during silence
					start := lastPacket
					if recStart.After(start) {
						start = recStart
					}
					if now.Sub(start) > 150*time.Millisecond {
						n := int(now.Sub(start).Seconds() * float64(c.format.Rate))
						if n > 0 && n < c.format.Rate*10 {
							if er := w.write(make([]float32, n*2)); er != nil {
								closeRec()
								e.update(func(s *Snapshot) { s.Status = er.Error() })
							}
						}
						lastPacket = now
					}
				}
			}
			if now.Sub(lastFFT) > 45*time.Millisecond {
				v := a.spectrum(c.format.Rate)
				lastFFT = now
				e.update(func(s *Snapshot) { s.Spectrum = v })
			}
			if w != nil {
				if now.Sub(lastHeader) > time.Second {
					if er := w.header(); er != nil {
						closeRec()
						e.update(func(s *Snapshot) { s.Status = er.Error() })
					}
					lastHeader = now
				}
				if w != nil {
					e.update(func(s *Snapshot) { s.Frames = w.frames; s.Bytes = w.bytes })
				}
			}
		}
	}
}
