package graphics

import "github.com/mokiat/lacking/render"

func newForwardSourceStage(api render.API) *ForwardSourceStage {
	return &ForwardSourceStage{
		api: api,
	}
}

var _ Stage = (*ForwardSourceStage)(nil)

// ForwardSourceStage is a stage that provides source textures for
// a forward pass renderer.
type ForwardSourceStage struct {
	api render.API

	framebufferWidth  uint32
	framebufferHeight uint32

	hdrTexture    render.Texture
	pendingWidth  uint32
	pendingHeight uint32
	pendingHDR    render.Texture
}

// HDRTexture returns the texture that contains the high dynamic range
// color information.
func (s *ForwardSourceStage) HDRTexture() render.Texture {
	if s.pendingHDR != nil {
		return s.pendingHDR
	}
	return s.hdrTexture
}

func (s *ForwardSourceStage) Allocate() {
	s.framebufferWidth = 32
	s.framebufferHeight = 32
	s.allocateTextures()
}

func (s *ForwardSourceStage) Release() {
	defer s.releaseTextures()
	defer releaseResource(s.pendingHDR)
}

func (s *ForwardSourceStage) PreRender(width, height uint32) {
	// Resize candidates are prepared and committed by the renderer so that a
	// failed allocation can leave the current frame's texture intact.
}

func (s *ForwardSourceStage) PrepareResize(width, height uint32) error {
	if s.framebufferWidth == width && s.framebufferHeight == height && s.pendingHDR == nil {
		return nil
	}
	texture := s.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Forward Source Texture",
		GenerateMipmaps: false,
		GammaCorrection: false,
		Format:          render.DataFormatRGBA16F,
		MipmapLayers: []render.Mipmap2DLayer{
			{
				Width:  width,
				Height: height,
			},
		},
	})
	if texture == nil {
		return errResourceAllocationFailed
	}
	releaseResource(s.pendingHDR)
	s.pendingWidth = width
	s.pendingHeight = height
	s.pendingHDR = texture
	return nil
}

func (s *ForwardSourceStage) CommitResize() {
	if s.pendingHDR == nil {
		return
	}
	releaseResource(s.hdrTexture)
	s.hdrTexture = s.pendingHDR
	s.framebufferWidth = s.pendingWidth
	s.framebufferHeight = s.pendingHeight
	s.pendingHDR = nil
}

func (s *ForwardSourceStage) AbortResize() {
	releaseResource(s.pendingHDR)
	s.pendingHDR = nil
}

func (s *ForwardSourceStage) Render(ctx StageContext) {
	// Nothing to do here.
}

func (s *ForwardSourceStage) PostRender() {
	// Nothing to do here.
}

func (s *ForwardSourceStage) allocateTextures() {
	texture := s.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Forward Source Texture",
		GenerateMipmaps: false,
		GammaCorrection: false,
		Format:          render.DataFormatRGBA16F,
		MipmapLayers: []render.Mipmap2DLayer{
			{
				Width:  s.framebufferWidth,
				Height: s.framebufferHeight,
			},
		},
	})
	if texture == nil {
		panic(errResourceAllocationFailed)
	}
	s.hdrTexture = texture
}

func (s *ForwardSourceStage) releaseTextures() {
	releaseResource(s.hdrTexture)
	s.hdrTexture = nil
}
