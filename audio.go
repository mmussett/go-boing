package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"

	"github.com/gogpu/gogpu/sound"
)

const (
	sampleRate = 22050
	panSteps   = 9
	boingLen   = 0.4
)

// boinger plays the bounce sample, panned left/right to follow the ball like the original stereo demo.
type boinger struct {
	dir   string
	files [panSteps]string
}

func newBoinger() (*boinger, error) {
	dir, err := os.MkdirTemp("", "go-boing-*")
	if err != nil {
		return nil, err
	}
	b := &boinger{dir: dir}
	mono := synthBoing()
	for i := range panSteps {
		pan := float64(i) / (panSteps - 1)
		b.files[i] = filepath.Join(dir, fmt.Sprintf("boing%d.wav", i))
		if err := os.WriteFile(b.files[i], encodeWAV(mono, pan), 0o600); err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
	}
	sound.SetEnabled(true)
	return b, nil
}

// play takes pan in [0,1], 0 = hard left.
func (b *boinger) play(pan float64) {
	i := int(math.Round(math.Max(0, math.Min(1, pan)) * (panSteps - 1)))
	_ = sound.PlayFile(b.files[i])
}

func (b *boinger) close() {
	os.RemoveAll(b.dir)
}

// synthBoing approximates the Amiga sample: a low, pitch-dropping thump with a hollow metallic ring.
func synthBoing() []float64 {
	n := int(boingLen * sampleRate)
	out := make([]float64, n)
	var ph1, ph2, ph3 float64
	rng := rand.New(rand.NewPCG(1, 984))
	peak := 0.0
	for i := range out {
		t := float64(i) / sampleRate
		f := 55 + 110*math.Exp(-t*18)
		ph1 += 2 * math.Pi * f / sampleRate
		ph2 += 2 * math.Pi * f * 2.76 / sampleRate
		ph3 += 2 * math.Pi * f * 5.4 / sampleRate

		body := math.Sin(ph1) * math.Exp(-t*7)
		ring := 0.35*math.Sin(ph2)*math.Exp(-t*14) + 0.12*math.Sin(ph3)*math.Exp(-t*25)
		click := (rng.Float64()*2 - 1) * math.Exp(-t*300) * 0.6
		attack := math.Min(1, t*sampleRate/40)

		v := math.Tanh(1.6 * attack * (body + ring + click))
		out[i] = v
		peak = math.Max(peak, math.Abs(v))
	}
	for i := range out {
		out[i] *= 0.9 / peak
	}
	return out
}

func encodeWAV(mono []float64, pan float64) []byte {
	const channels, bits = 2, 16
	l := math.Cos(pan * math.Pi / 2)
	r := math.Sin(pan * math.Pi / 2)
	dataLen := len(mono) * channels * bits / 8

	buf := make([]byte, 44+dataLen)
	copy(buf[0:], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+dataLen))
	copy(buf[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1)
	binary.LittleEndian.PutUint16(buf[22:], channels)
	binary.LittleEndian.PutUint32(buf[24:], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:], sampleRate*channels*bits/8)
	binary.LittleEndian.PutUint16(buf[32:], channels*bits/8)
	binary.LittleEndian.PutUint16(buf[34:], bits)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(dataLen))

	o := 44
	for _, v := range mono {
		binary.LittleEndian.PutUint16(buf[o:], uint16(int16(v*l*32767)))
		binary.LittleEndian.PutUint16(buf[o+2:], uint16(int16(v*r*32767)))
		o += 4
	}
	return buf
}
