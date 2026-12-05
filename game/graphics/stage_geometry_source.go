package graphics

import "github.com/mokiat/lacking/render"

func newGeometrySourceStage(api render.API) *GeometrySourceStage {
	return &GeometrySourceStage{
		api: api,
	}
}

var _ Stage = (*GeometrySourceStage)(nil)

// GeometrySourceStage is a stage that provides source textures for
// a geometry pass renderer.
type GeometrySourceStage struct {
	api render.API

	framebufferWidth  uint32
	framebufferHeight uint32

	albedoMetallicTexture  render.Texture
	normalRoughnessTexture render.Texture
	pendingWidth           uint32
	pendingHeight          uint32
	pendingAlbedoMetallic  render.Texture
	pendingNormalRoughness render.Texture
}

// AlbedoMetallicTexture returns the texture that contains the albedo
// color in the RGB channels and the metallic factor in the A channel.
func (s *GeometrySourceStage) AlbedoMetallicTexture() render.Texture {
	if s.pendingAlbedoMetallic != nil {
		return s.pendingAlbedoMetallic
	}
	return s.albedoMetallicTexture
}

// NormalRoughnessTexture returns the texture that contains the normal
// vector in the RGB channels and the roughness factor in the A channel.
func (s *GeometrySourceStage) NormalRoughnessTexture() render.Texture {
	if s.pendingNormalRoughness != nil {
		return s.pendingNormalRoughness
	}
	return s.normalRoughnessTexture
}

func (s *GeometrySourceStage) Allocate() {
	s.framebufferWidth = 32
	s.framebufferHeight = 32
	s.allocateTextures()
}

func (s *GeometrySourceStage) Release() {
	defer s.releaseTextures()
	defer func() {
		releaseResource(s.pendingAlbedoMetallic)
		releaseResource(s.pendingNormalRoughness)
	}()
}

func (s *GeometrySourceStage) PreRender(width, height uint32) {
	// Resize candidates are prepared and committed by the renderer.
}

func (s *GeometrySourceStage) PrepareResize(width, height uint32) error {
	if s.framebufferWidth == width && s.framebufferHeight == height &&
		s.pendingAlbedoMetallic == nil && s.pendingNormalRoughness == nil {
		return nil
	}
	albedoMetallicTexture := s.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Geometry Source Albedo Texture",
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
	if albedoMetallicTexture == nil {
		return errResourceAllocationFailed
	}
	normalRoughnessTexture := s.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Geometry Source Normal Texture",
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
	if normalRoughnessTexture == nil {
		releaseResource(albedoMetallicTexture)
		return errResourceAllocationFailed
	}
	releaseResource(s.pendingAlbedoMetallic)
	releaseResource(s.pendingNormalRoughness)
	s.pendingWidth = width
	s.pendingHeight = height
	s.pendingAlbedoMetallic = albedoMetallicTexture
	s.pendingNormalRoughness = normalRoughnessTexture
	return nil
}

func (s *GeometrySourceStage) CommitResize() {
	if s.pendingAlbedoMetallic == nil || s.pendingNormalRoughness == nil {
		return
	}
	releaseResource(s.albedoMetallicTexture)
	releaseResource(s.normalRoughnessTexture)
	s.albedoMetallicTexture = s.pendingAlbedoMetallic
	s.normalRoughnessTexture = s.pendingNormalRoughness
	s.framebufferWidth = s.pendingWidth
	s.framebufferHeight = s.pendingHeight
	s.pendingAlbedoMetallic = nil
	s.pendingNormalRoughness = nil
}

func (s *GeometrySourceStage) AbortResize() {
	releaseResource(s.pendingAlbedoMetallic)
	releaseResource(s.pendingNormalRoughness)
	s.pendingAlbedoMetallic = nil
	s.pendingNormalRoughness = nil
}

func (s *GeometrySourceStage) Render(ctx StageContext) {
	// Nothing to do here.
}

func (s *GeometrySourceStage) PostRender() {
	// Nothing to do here.
}

func (s *GeometrySourceStage) allocateTextures() {
	albedoMetallicTexture := s.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Geometry Source Albedo Texture",
		GenerateMipmaps: false,
		GammaCorrection: false,
		Format:          render.DataFormatRGBA8,
		MipmapLayers: []render.Mipmap2DLayer{
			{
				Width:  s.framebufferWidth,
				Height: s.framebufferHeight,
			},
		},
	})
	if albedoMetallicTexture == nil {
		panic(errResourceAllocationFailed)
	}
	normalRoughnessTexture := s.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           "Geometry Source Normal Texture",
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
	if normalRoughnessTexture == nil {
		releaseResource(albedoMetallicTexture)
		panic(errResourceAllocationFailed)
	}
	s.albedoMetallicTexture = albedoMetallicTexture
	s.normalRoughnessTexture = normalRoughnessTexture
}

func (s *GeometrySourceStage) releaseTextures() {
	releaseResource(s.albedoMetallicTexture)
	releaseResource(s.normalRoughnessTexture)
	s.albedoMetallicTexture = nil
	s.normalRoughnessTexture = nil
}
