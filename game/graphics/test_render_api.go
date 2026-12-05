package graphics

import "github.com/mokiat/lacking/render"

type resourceTrackingHandle struct {
	api      *resourceTrackingAPI
	id       int
	width    uint32
	height   uint32
	released bool
}

func (h *resourceTrackingHandle) Release() {
	if h != nil && !h.released {
		h.released = true
		h.api.released[h] = true
	}
}

type trackedTexture struct{ resourceTrackingHandle }

func (t *trackedTexture) Label() string  { return "test texture" }
func (t *trackedTexture) Width() uint32  { return t.width }
func (t *trackedTexture) Height() uint32 { return t.height }
func (t *trackedTexture) Depth() uint32  { return 1 }

type trackedFramebuffer struct{ resourceTrackingHandle }

func (f *trackedFramebuffer) Label() string { return "test framebuffer" }

type testTexture struct {
	render.TextureMarker
	resource *trackedTexture
}

func (t *testTexture) Release()      { t.resource.Release() }
func (t *testTexture) Label() string { return t.resource.Label() }
func (t *testTexture) Width() uint32 { return t.resource.Width() }
func (t *testTexture) Height() uint32 {
	return t.resource.Height()
}
func (t *testTexture) Depth() uint32 { return t.resource.Depth() }

type testFramebuffer struct {
	render.FramebufferMarker
	resource *trackedFramebuffer
}

func (f *testFramebuffer) Release()      { f.resource.Release() }
func (f *testFramebuffer) Label() string { return f.resource.Label() }

type resourceTrackingAPI struct {
	render.API

	nextResourceID       int
	released             map[*resourceTrackingHandle]bool
	failNextColorTexture bool
	failNextFramebuffer  bool
}

func newResourceTrackingAPI() *resourceTrackingAPI {
	return &resourceTrackingAPI{released: make(map[*resourceTrackingHandle]bool)}
}

func (a *resourceTrackingAPI) CreateColorTexture2D(info render.ColorTexture2DInfo) render.Texture {
	if a.failNextColorTexture {
		a.failNextColorTexture = false
		return nil
	}
	layer := info.MipmapLayers[0]
	return &testTexture{
		resource: &trackedTexture{
			resourceTrackingHandle: a.newHandle(layer.Width, layer.Height),
		},
	}
}

func (a *resourceTrackingAPI) CreateFramebuffer(info render.FramebufferInfo) render.Framebuffer {
	if a.failNextFramebuffer {
		a.failNextFramebuffer = false
		return nil
	}
	return &testFramebuffer{
		resource: &trackedFramebuffer{
			resourceTrackingHandle: a.newHandle(0, 0),
		},
	}
}

func (a *resourceTrackingAPI) CreateDepthTexture2D(info render.DepthTexture2DInfo) render.Texture {
	return &testTexture{
		resource: &trackedTexture{
			resourceTrackingHandle: a.newHandle(info.Width, info.Height),
		},
	}
}

func (a *resourceTrackingAPI) newHandle(width, height uint32) resourceTrackingHandle {
	a.nextResourceID++
	return resourceTrackingHandle{
		api:    a,
		id:     a.nextResourceID,
		width:  width,
		height: height,
	}
}
