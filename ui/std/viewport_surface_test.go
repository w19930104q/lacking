package std

import (
	"testing"

	"github.com/mokiat/lacking/render"
	"github.com/mokiat/lacking/ui"
)

func TestViewportSurfaceKeepsPreviousFramebufferWhenResizeFails(t *testing.T) {
	api := newViewportTestAPI()
	surface := viewportSurface{api: api}
	surface.createFramebuffer(400, 300)
	originalTexture := surface.colorTexture
	originalFramebuffer := surface.framebuffer

	api.failNextColorTexture = true
	if surface.prepareFramebuffer(800, 600) {
		t.Fatal("expected framebuffer preparation to fail")
	}
	if surface.colorTexture != originalTexture || surface.framebuffer != originalFramebuffer {
		t.Fatal("previous framebuffer must remain usable after failed preparation")
	}
	if surface.pendingFramebuffer != nil || surface.pendingColorTexture != nil {
		t.Fatal("failed candidate resources must be released")
	}

	if !surface.prepareFramebuffer(800, 600) {
		t.Fatal("framebuffer preparation failed")
	}
	renderedFramebuffer := render.Framebuffer(nil)
	renderedSize := ui.Size{}
	surface.onRender = func(framebuffer render.Framebuffer, size ui.Size) {
		renderedFramebuffer = framebuffer
		renderedSize = size
	}
	surface.renderPending()
	if renderedFramebuffer != surface.pendingFramebuffer {
		t.Fatal("new framebuffer must be rendered before it replaces the previous one")
	}
	if renderedSize.Width != 800 || renderedSize.Height != 600 {
		t.Fatalf("rendered size = %v, want 800x600", renderedSize)
	}
	if surface.framebuffer != originalFramebuffer {
		t.Fatal("previous framebuffer must remain active until the new frame is committed")
	}

	surface.commitFramebuffer()
	if surface.framebuffer == originalFramebuffer || surface.colorTexture == originalTexture {
		t.Fatal("new framebuffer must become active after commit")
	}
	if surface.framebuffer == nil || surface.colorTexture == nil {
		t.Fatal("new framebuffer must remain active after commit")
	}
}

type viewportTestAPI struct {
	render.API
	nextResourceID       int
	failNextColorTexture bool
	failNextFramebuffer  bool
}

func newViewportTestAPI() *viewportTestAPI {
	return &viewportTestAPI{}
}

func (a *viewportTestAPI) CreateColorTexture2D(info render.ColorTexture2DInfo) render.Texture {
	if a.failNextColorTexture {
		a.failNextColorTexture = false
		return nil
	}
	a.nextResourceID++
	return &viewportTestTexture{
		TextureMarker: nil,
		id:            a.nextResourceID,
		width:         info.MipmapLayers[0].Width,
		height:        info.MipmapLayers[0].Height,
	}
}

func (a *viewportTestAPI) CreateFramebuffer(info render.FramebufferInfo) render.Framebuffer {
	if a.failNextFramebuffer {
		a.failNextFramebuffer = false
		return nil
	}
	a.nextResourceID++
	return &viewportTestFramebuffer{
		FramebufferMarker: nil,
		id:                a.nextResourceID,
	}
}

type viewportTestTexture struct {
	render.TextureMarker
	id     int
	width  uint32
	height uint32
}

func (t *viewportTestTexture) Release()      {}
func (t *viewportTestTexture) Label() string { return "viewport test texture" }
func (t *viewportTestTexture) Width() uint32 { return t.width }
func (t *viewportTestTexture) Height() uint32 {
	return t.height
}
func (t *viewportTestTexture) Depth() uint32 { return 1 }

type viewportTestFramebuffer struct {
	render.FramebufferMarker
	id int
}

func (f *viewportTestFramebuffer) Release()      {}
func (f *viewportTestFramebuffer) Label() string { return "viewport test framebuffer" }

func TestViewportSurfaceRollsBackFramebufferCandidate(t *testing.T) {
	api := newViewportTestAPI()
	surface := viewportSurface{api: api}
	surface.createFramebuffer(400, 300)
	originalTexture := surface.colorTexture
	originalFramebuffer := surface.framebuffer

	api.failNextFramebuffer = true
	if surface.prepareFramebuffer(800, 600) {
		t.Fatal("expected framebuffer candidate creation to fail")
	}
	if surface.colorTexture != originalTexture || surface.framebuffer != originalFramebuffer {
		t.Fatal("previous framebuffer must remain active when framebuffer creation fails")
	}
	if surface.pendingColorTexture != nil || surface.pendingFramebuffer != nil {
		t.Fatal("candidate color texture must be released when framebuffer creation fails")
	}
}
