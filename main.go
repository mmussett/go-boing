// Amiga Boing Ball demo (1984) recreated with gogpu.
//
// Usage: CGO_ENABLED=0 go run .
package main

import (
	_ "embed"
	"encoding/binary"
	"log"
	"math"
	"time"

	"github.com/gogpu/gogpu"
	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
)

//go:embed shader.wgsl
var shaderWGSL string

const (
	uniformSize = 32

	ballRadius = 72.0
	minX       = ballRadius + 8
	maxX       = 640 - ballRadius - 40
	floorY     = 420 - ballRadius
	peakY      = ballRadius + 24
	gravity    = 900.0
	speedX     = 130.0
	spinRate   = 2.2
	tilt       = -0.3
)

type ball struct {
	x, y, vx, vy, spin float64
}

func newBall() *ball {
	return &ball{x: minX, y: peakY, vx: speedX}
}

// update advances the ball and reports whether it hit a wall or the floor.
func (b *ball) update(dt float64) (bounced bool) {
	b.x += b.vx * dt
	if b.x < minX {
		b.x, b.vx = 2*minX-b.x, -b.vx
		bounced = true
	} else if b.x > maxX {
		b.x, b.vx = 2*maxX-b.x, -b.vx
		bounced = true
	}

	b.vy += gravity * dt
	b.y += b.vy * dt
	if b.y > floorY {
		b.y = floorY - (b.y - floorY)
		b.vy = -math.Sqrt(2 * gravity * (floorY - peakY))
		bounced = true
	}

	b.spin += math.Copysign(spinRate, b.vx) * dt
	return bounced
}

func (b *ball) pan() float64 {
	return (b.x - minX) / (maxX - minX)
}

type renderer struct {
	dev      *wgpu.Device
	uniform  *wgpu.Buffer
	bgl      *wgpu.BindGroupLayout
	layout   *wgpu.PipelineLayout
	bg       *wgpu.BindGroup
	pipeline *wgpu.RenderPipeline
	srgb     bool
	buf      [uniformSize]byte
}

func newRenderer(dev *wgpu.Device, format gputypes.TextureFormat) (*renderer, error) {
	r := &renderer{dev: dev, srgb: format.IsSrgb()}
	var err error

	r.uniform, err = dev.CreateBuffer(&wgpu.BufferDescriptor{
		Label: "boing params", Size: uniformSize,
		Usage: wgpu.BufferUsageUniform | wgpu.BufferUsageCopyDst,
	})
	if err != nil {
		return nil, err
	}

	sm, err := dev.CreateShaderModule(&wgpu.ShaderModuleDescriptor{WGSL: shaderWGSL})
	if err != nil {
		return nil, err
	}
	defer sm.Release()

	r.bgl, err = dev.CreateBindGroupLayout(&wgpu.BindGroupLayoutDescriptor{
		Entries: []gputypes.BindGroupLayoutEntry{{
			Binding:    0,
			Visibility: wgpu.ShaderStageFragment,
			Buffer:     &gputypes.BufferBindingLayout{Type: gputypes.BufferBindingTypeUniform, MinBindingSize: uniformSize},
		}},
	})
	if err != nil {
		return nil, err
	}

	r.layout, err = dev.CreatePipelineLayout(&wgpu.PipelineLayoutDescriptor{BindGroupLayouts: []*wgpu.BindGroupLayout{r.bgl}})
	if err != nil {
		return nil, err
	}

	r.bg, err = dev.CreateBindGroup(&wgpu.BindGroupDescriptor{Layout: r.bgl, Entries: []wgpu.BindGroupEntry{
		{Binding: 0, Buffer: r.uniform, Size: uniformSize},
	}})
	if err != nil {
		return nil, err
	}

	r.pipeline, err = dev.CreateRenderPipeline(&wgpu.RenderPipelineDescriptor{
		Layout:    r.layout,
		Vertex:    wgpu.VertexState{Module: sm, EntryPoint: "vs_main"},
		Primitive: gputypes.PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList},
		Fragment: &wgpu.FragmentState{
			Module: sm, EntryPoint: "fs_main",
			Targets: []gputypes.ColorTargetState{{Format: format, WriteMask: gputypes.ColorWriteMaskAll}},
		},
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (r *renderer) draw(view *wgpu.TextureView, w, h uint32, b *ball) error {
	linearize := float32(0)
	if r.srgb {
		linearize = 1
	}
	for i, v := range []float32{
		float32(w), float32(h),
		float32(b.x), float32(b.y),
		ballRadius, float32(b.spin), tilt, linearize,
	} {
		binary.LittleEndian.PutUint32(r.buf[i*4:], math.Float32bits(v))
	}
	if err := r.dev.Queue().WriteBuffer(r.uniform, 0, r.buf[:]); err != nil {
		return err
	}

	enc, err := r.dev.CreateCommandEncoder(nil)
	if err != nil {
		return err
	}
	rp, err := enc.BeginRenderPass(&wgpu.RenderPassDescriptor{
		ColorAttachments: []wgpu.RenderPassColorAttachment{{
			View: view, LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore,
			ClearValue: gputypes.Color{A: 1},
		}},
	})
	if err != nil {
		return err
	}
	rp.SetPipeline(r.pipeline)
	rp.SetBindGroup(0, r.bg, nil)
	rp.Draw(gputypes.DrawArgs{VertexCount: 3, InstanceCount: 1})
	rp.End()
	cmds, err := enc.Finish()
	if err != nil {
		return err
	}
	_, err = r.dev.Queue().Submit(cmds)
	return err
}

func (r *renderer) release() {
	for _, res := range []interface{ Release() }{r.pipeline, r.bg, r.layout, r.bgl, r.uniform} {
		res.Release()
	}
}

func main() {
	app := gogpu.NewApp(gogpu.DefaultConfig().
		WithTitle("Boing!").
		WithSize(960, 720).
		WithContinuousRender(true))

	b := newBall()
	audio, err := newBoinger()
	if err != nil {
		log.Printf("sound disabled: %v", err)
	}
	var r *renderer
	last := time.Now()

	app.OnDraw(func(dc *gogpu.Context) {
		p := app.GPUContextProvider()
		view := dc.SurfaceView()
		if p == nil || view == nil {
			return
		}
		if r == nil {
			var err error
			if r, err = newRenderer(wgpu.DeviceFromHandle(p.Device()), p.SurfaceFormat()); err != nil {
				log.Fatal(err)
			}
			log.Printf("GPU backend: %s", dc.Backend())
			last = time.Now()
		}

		now := time.Now()
		if b.update(min(now.Sub(last).Seconds(), 0.05)) && audio != nil {
			audio.play(b.pan())
		}
		last = now

		w, h := dc.SurfaceSize()
		if err := r.draw(view, w, h, b); err != nil {
			log.Printf("draw: %v", err)
		}
	})

	app.OnClose(func() {
		if r != nil {
			r.release()
		}
		if audio != nil {
			audio.close()
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
