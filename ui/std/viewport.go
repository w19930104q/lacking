package std

import (
	"time"

	"github.com/mokiat/gog/opt"
	"github.com/mokiat/lacking/render"
	"github.com/mokiat/lacking/ui"
	co "github.com/mokiat/lacking/ui/component"
)

var (
	ViewportInitialFBWidth  = uint32(400)
	ViewportInitialFBHeight = uint32(300)
)

// Viewport represents a component that uses low-level API calls to render
// an external scene, unlike other components that rely on the Canvas API.
var Viewport = co.Define[*viewportComponent]()

// ViewportData holds the data for a Viewport component.
type ViewportData struct {
	API         render.API
	ForceRedraw bool
}

// ViewportCallbackData holds the callback data for a Viewport component.
type ViewportCallbackData struct {
	OnKeyboardEvent func(element *ui.Element, event ui.KeyboardEvent) bool
	OnMouseEvent    func(element *ui.Element, event ui.MouseEvent) bool
	OnRender        func(framebuffer render.Framebuffer, fbSize ui.Size)
}

type viewportComponent struct {
	co.BaseComponent

	surface     viewportSurface
	forceRedraw bool

	fbResizeBlocked bool
	fbDesiredWidth  uint32
	fbDesiredHeight uint32
	pendingRendered bool

	onKeyboardEvent func(element *ui.Element, event ui.KeyboardEvent) bool
	onMouseEvent    func(element *ui.Element, event ui.MouseEvent) bool
	onRender        func(framebuffer render.Framebuffer, fbSize ui.Size)
}

func (c *viewportComponent) OnCreate() {
	data := co.GetData[ViewportData](c.Properties())
	c.surface.api = data.API
	c.forceRedraw = data.ForceRedraw

	callbackData := co.GetOptionalCallbackData(c.Properties(), ViewportCallbackData{})
	c.onKeyboardEvent = callbackData.OnKeyboardEvent
	if c.onKeyboardEvent == nil {
		c.onKeyboardEvent = func(element *ui.Element, event ui.KeyboardEvent) bool {
			return false
		}
	}
	c.onMouseEvent = callbackData.OnMouseEvent
	if c.onMouseEvent == nil {
		c.onMouseEvent = func(element *ui.Element, event ui.MouseEvent) bool {
			return false
		}
	}
	c.onRender = callbackData.OnRender
	if c.onRender == nil {
		c.onRender = func(framebuffer render.Framebuffer, fbSize ui.Size) {}
	}

	c.surface.onRender = c.onRender
	c.surface.createFramebuffer(ViewportInitialFBWidth, ViewportInitialFBHeight)
}

func (c *viewportComponent) OnDelete() {
	c.surface.releaseFramebuffer()
}

func (c *viewportComponent) Render() co.Instance {
	return co.New(co.Element, func() {
		co.WithLayoutData(c.Properties().LayoutData())
		co.WithData(co.ElementData{
			Essence:       c,
			CanAutoFocus:  opt.V(true),
			CreateFocused: true,
		})
		co.WithChildren(c.Properties().Children())
	})
}

func (c *viewportComponent) OnKeyboardEvent(element *ui.Element, event ui.KeyboardEvent) bool {
	return c.onKeyboardEvent(element, event)
}

func (c *viewportComponent) OnMouseEvent(element *ui.Element, event ui.MouseEvent) bool {
	return c.onMouseEvent(element, event)
}

func (c *viewportComponent) OnRender(element *ui.Element, canvas *ui.Canvas) {
	size := element.Bounds().Size
	c.fbDesiredWidth = uint32(size.Width)
	c.fbDesiredHeight = uint32(size.Height)

	if c.fbDesiredWidth != 0 && c.fbDesiredHeight != 0 &&
		(c.fbDesiredWidth != c.surface.fbWidth || c.fbDesiredHeight != c.surface.fbHeight) &&
		!c.surface.hasPendingFramebuffer() {
		if !c.fbResizeBlocked {
			if !c.surface.prepareFramebuffer(c.fbDesiredWidth, c.fbDesiredHeight) {
				co.After(c.Scope(), time.Second, func() {
					element.Invalidate()
				})
			}
			c.fbResizeBlocked = true

			co.After(c.Scope(), time.Second, func() {
				c.fbResizeBlocked = false
				element.Invalidate()
			})
		}
	}

	drawBounds := canvas.DrawBounds(element, false)

	if c.surface.onRender != nil {
		if c.pendingRendered {
			c.surface.commitFramebuffer()
			c.pendingRendered = false
		}

		canvas.DrawSurface(
			&c.surface,
			drawBounds.Position,
			drawBounds.Size,
		)

		if c.surface.hasPendingFramebuffer() && !c.pendingRendered {
			c.surface.renderPending()
			c.pendingRendered = true
		}
	} else {
		canvas.Reset()
		canvas.Rectangle(
			drawBounds.Position,
			drawBounds.Size,
		)
		canvas.Fill(ui.Fill{
			Rule:  ui.FillRuleSimple,
			Color: BackgroundColor,
		})
	}

	if c.forceRedraw {
		element.Invalidate()
	}
}

type viewportSurface struct {
	api          render.API
	colorTexture render.Texture
	framebuffer  render.Framebuffer

	fbWidth  uint32
	fbHeight uint32

	pendingColorTexture render.Texture
	pendingFramebuffer  render.Framebuffer
	pendingWidth        uint32
	pendingHeight       uint32

	onRender func(framebuffer render.Framebuffer, size ui.Size)
}

func (c *viewportSurface) Render() (render.Texture, ui.Size) {
	fbSize := ui.NewSize(int(c.fbWidth), int(c.fbHeight))
	c.onRender(c.framebuffer, fbSize)
	return c.colorTexture, fbSize
}

func (c *viewportSurface) renderPending() {
	fbSize := ui.NewSize(int(c.pendingWidth), int(c.pendingHeight))
	c.onRender(c.pendingFramebuffer, fbSize)
}

func (c *viewportSurface) createFramebuffer(width, height uint32) {
	colorTexture := c.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Viewport Color Texture",
		GenerateMipmaps: false,
		GammaCorrection: false,
		Format:          render.DataFormatRGBA8,
		MipmapLayers: []render.Mipmap2DLayer{
			{
				Width:  width,
				Height: height,
			},
		},
	})
	if colorTexture == nil {
		panic("failed to allocate viewport color texture")
	}
	framebuffer := c.api.CreateFramebuffer(render.FramebufferInfo{
		ColorAttachments: [4]opt.T[render.TextureAttachment]{
			opt.V(render.PlainTextureAttachment(colorTexture)),
		},
	})
	if framebuffer == nil {
		colorTexture.Release()
		panic("failed to allocate viewport framebuffer")
	}
	c.fbWidth = width
	c.fbHeight = height
	c.colorTexture = colorTexture
	c.framebuffer = framebuffer
}

func (c *viewportSurface) prepareFramebuffer(width, height uint32) bool {
	colorTexture := c.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Viewport Color Texture",
		GenerateMipmaps: false,
		GammaCorrection: false,
		Format:          render.DataFormatRGBA8,
		MipmapLayers: []render.Mipmap2DLayer{
			{
				Width:  width,
				Height: height,
			},
		},
	})
	if colorTexture == nil {
		return false
	}
	framebuffer := c.api.CreateFramebuffer(render.FramebufferInfo{
		ColorAttachments: [4]opt.T[render.TextureAttachment]{
			opt.V(render.PlainTextureAttachment(colorTexture)),
		},
	})
	if framebuffer == nil {
		colorTexture.Release()
		return false
	}
	c.releasePendingFramebuffer()
	c.pendingColorTexture = colorTexture
	c.pendingFramebuffer = framebuffer
	c.pendingWidth = width
	c.pendingHeight = height
	return true
}

func (c *viewportSurface) commitFramebuffer() {
	if c.pendingFramebuffer == nil {
		return
	}
	if c.framebuffer != nil {
		c.framebuffer.Release()
	}
	if c.colorTexture != nil {
		c.colorTexture.Release()
	}
	c.colorTexture = c.pendingColorTexture
	c.framebuffer = c.pendingFramebuffer
	c.fbWidth = c.pendingWidth
	c.fbHeight = c.pendingHeight
	c.pendingColorTexture = nil
	c.pendingFramebuffer = nil
}

func (c *viewportSurface) hasPendingFramebuffer() bool {
	return c.pendingFramebuffer != nil
}

func (c *viewportSurface) releaseFramebuffer() {
	if c.framebuffer != nil {
		c.framebuffer.Release()
		c.framebuffer = nil
	}
	if c.colorTexture != nil {
		c.colorTexture.Release()
		c.colorTexture = nil
	}
	c.releasePendingFramebuffer()
}

func (c *viewportSurface) releasePendingFramebuffer() {
	if c.pendingFramebuffer != nil {
		c.pendingFramebuffer.Release()
		c.pendingFramebuffer = nil
	}
	if c.pendingColorTexture != nil {
		c.pendingColorTexture.Release()
		c.pendingColorTexture = nil
	}
}
