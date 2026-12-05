package graphics

import "github.com/mokiat/lacking/render"

func newDepthSourceStage(api render.API) *DepthSourceStage {
	return &DepthSourceStage{
		api: api,
	}
}

var _ Stage = (*DepthSourceStage)(nil)

// DepthSourceStage is a stage that provides a depth source texture.
type DepthSourceStage struct {
	api render.API

	framebufferWidth  uint32
	framebufferHeight uint32

	depthTexture  render.Texture
	pendingWidth  uint32
	pendingHeight uint32
	pendingDepth  render.Texture
}

// DepthTexture returns the texture that contains the depth information.
func (s *DepthSourceStage) DepthTexture() render.Texture {
	if s.pendingDepth != nil {
		return s.pendingDepth
	}
	return s.depthTexture
}

func (s *DepthSourceStage) Allocate() {
	s.framebufferWidth = 32
	s.framebufferHeight = 32
	s.allocateTextures()
}

func (s *DepthSourceStage) Release() {
	defer s.releaseTextures()
	defer releaseResource(s.pendingDepth)
}

func (s *DepthSourceStage) PreRender(width, height uint32) {
	// Resize candidates are prepared and committed by the renderer.
}

func (s *DepthSourceStage) PrepareResize(width, height uint32) error {
	if s.framebufferWidth == width && s.framebufferHeight == height && s.pendingDepth == nil {
		return nil
	}
	texture := s.api.CreateDepthTexture2D(render.DepthTexture2DInfo{
		Label:  "Depth Source Texture",
		Width:  width,
		Height: height,
	})
	if texture == nil {
		return errResourceAllocationFailed
	}
	releaseResource(s.pendingDepth)
	s.pendingWidth = width
	s.pendingHeight = height
	s.pendingDepth = texture
	return nil
}

func (s *DepthSourceStage) CommitResize() {
	if s.pendingDepth == nil {
		return
	}
	releaseResource(s.depthTexture)
	s.depthTexture = s.pendingDepth
	s.framebufferWidth = s.pendingWidth
	s.framebufferHeight = s.pendingHeight
	s.pendingDepth = nil
}

func (s *DepthSourceStage) AbortResize() {
	releaseResource(s.pendingDepth)
	s.pendingDepth = nil
}

func (s *DepthSourceStage) Render(ctx StageContext) {
	// Nothing to do here.
}

func (s *DepthSourceStage) PostRender() {
	// Nothing to do here.
}

func (s *DepthSourceStage) allocateTextures() {
	texture := s.api.CreateDepthTexture2D(render.DepthTexture2DInfo{
		Label:  "Depth Source Texture",
		Width:  s.framebufferWidth,
		Height: s.framebufferHeight,
	})
	if texture == nil {
		panic(errResourceAllocationFailed)
	}
	s.depthTexture = texture
}

func (s *DepthSourceStage) releaseTextures() {
	releaseResource(s.depthTexture)
	s.depthTexture = nil
}
