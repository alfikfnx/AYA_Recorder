package main

import (
	"encoding/binary"
	"math"
)

type Format struct {
	Rate, Channels, Bits, Block int
	Float                       bool
}

func decode(b []byte, f Format, n, pair int, silent bool) []float32 {
	out := make([]float32, n*2)
	if silent {
		return out
	}
	if pair < 0 || pair+1 >= f.Channels {
		pair = 0
	}
	for i := 0; i < n; i++ {
		for c := 0; c < 2; c++ {
			ch := pair + c
			if ch >= f.Channels {
				ch = 0
			}
			j := i*f.Block + ch*f.Bits/8
			var x float32
			switch f.Bits {
			case 16:
				x = float32(int16(binary.LittleEndian.Uint16(b[j:]))) / 32768
			case 24:
				v := int32(b[j]) | int32(b[j+1])<<8 | int32(b[j+2])<<16
				x = float32(v<<8>>8) / 8388608
			case 32:
				if f.Float {
					x = math.Float32frombits(binary.LittleEndian.Uint32(b[j:]))
				} else {
					x = float32(int32(binary.LittleEndian.Uint32(b[j:]))) / 2147483648
				}
			}
			out[i*2+c] = x
		}
	}
	return out
}
