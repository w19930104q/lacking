package graphics

import (
	"github.com/mokiat/gog/opt"
	"github.com/mokiat/lacking/debug/metric"
	"github.com/mokiat/lacking/game/graphics/internal"
	"github.com/mokiat/lacking/render"
	"github.com/mokiat/lacking/render/ubo"
)

const (
	bloomDownsampleHDRImageSlot = 0
	bloomBlurSourceImageSlot    = 0

	bloomDefaultBlurIterations = 2
)

// BloomStageInput is used to configure a BloomStage.
type BloomStageInput struct {
	HDRTexture StageTextureParameter
}

func newBloomStage(api render.API, shaders ShaderCollection, data *commonStageData, input BloomStageInput) *BloomStage {
	return &BloomStage{
		api:     api,
		shaders: shaders,
		data:    data,

		inHDRTexture: input.HDRTexture,
		iterations:   bloomDefaultBlurIterations,
	}
}

var _ Stage = (*BloomStage)(nil)

// BloomStage is a stage that produces a bloom overlay texture.
type BloomStage struct {
	api     render.API
	shaders ShaderCollection
	data    *commonStageData

	inHDRTexture StageTextureParameter
	iterations   int

	framebufferWidth  uint32
	framebufferHeight uint32

	pingFramebuffer render.Framebuffer
	pingTexture     render.Texture

	pongFramebuffer render.Framebuffer
	pongTexture     render.Texture

	pendingFramebufferWidth  uint32
	pendingFramebufferHeight uint32
	pendingPingFramebuffer   render.Framebuffer
	pendingPingTexture       render.Texture
	pendingPongFramebuffer   render.Framebuffer
	pendingPongTexture       render.Texture

	downsampleProgram  render.Program
	downsamplePipeline render.Pipeline
	downsampleSampler  render.Sampler

	blurProgram  render.Program
	blurPipeline render.Pipeline
	blurSampler  render.Sampler
}

// Iterations returns the number of blur iterations that are
// performed on the bloom overlay texture.
func (s *BloomStage) Iterations() int {
	return s.iterations
}

// SetIterations sets the number of blur iterations that should be
// performed on the bloom overlay texture.
func (s *BloomStage) SetIterations(iterations int) {
	s.iterations = iterations
}

// BloomTexture returns the texture that contains the bloom overlay.
func (s *BloomStage) BloomTexture() render.Texture {
	if s.pendingPingTexture != nil {
		return s.pendingPingTexture
	}
	return s.pingTexture
}

func (s *BloomStage) Allocate() {
	quadShape := s.data.QuadShape()

	s.allocateTextures(1, 1)

	s.downsampleProgram = s.api.CreateProgram(render.ProgramInfo{
		Label:      "Bloom Downsample Program",
		SourceCode: s.shaders.BloomDownsampleSet(),
		TextureBindings: []render.TextureBinding{
			render.NewTextureBinding("lackingSourceImage", bloomDownsampleHDRImageSlot),
		},
	})
	s.downsamplePipeline = s.api.CreatePipeline(render.PipelineInfo{
		Label:           "Bloom Downsample Pipeline",
		Program:         s.downsampleProgram,
		VertexArray:     quadShape.VertexArray(),
		Topology:        quadShape.Topology(),
		Culling:         render.CullModeBack,
		FrontFace:       render.FaceOrientationCCW,
		DepthTest:       false,
		DepthWrite:      false,
		DepthComparison: render.ComparisonAlways,
		StencilTest:     false,
		ColorWrite:      [4]bool{true, true, true, true},
		BlendEnabled:    false,
	})
	s.downsampleSampler = s.api.CreateSampler(render.SamplerInfo{
		Label:      "Bloom Downsample Sampler",
		Wrapping:   render.WrapModeClamp,
		Filtering:  render.FilterModeNearest,
		Mipmapping: false,
	})

	s.blurProgram = s.api.CreateProgram(render.ProgramInfo{
		Label:      "Bloom Blur Program",
		SourceCode: s.shaders.BloomBlurSet(),
		TextureBindings: []render.TextureBinding{
			render.NewTextureBinding("lackingSourceImage", bloomBlurSourceImageSlot),
		},
		UniformBindings: []render.UniformBinding{
			render.NewUniformBinding("BloomBlurData", internal.UniformBufferBindingBloom),
		},
	})
	s.blurPipeline = s.api.CreatePipeline(render.PipelineInfo{
		Label:           "Bloom Blur Pipeline",
		Program:         s.blurProgram,
		VertexArray:     quadShape.VertexArray(),
		Topology:        quadShape.Topology(),
		Culling:         render.CullModeBack,
		FrontFace:       render.FaceOrientationCCW,
		DepthTest:       false,
		DepthWrite:      false,
		DepthComparison: render.ComparisonAlways,
		StencilTest:     false,
		ColorWrite:      [4]bool{true, true, true, true},
		BlendEnabled:    false,
	})
	s.blurSampler = s.api.CreateSampler(render.SamplerInfo{
		Wrapping:   render.WrapModeClamp,
		Filtering:  render.FilterModeNearest,
		Mipmapping: false,
	})
}

func (s *BloomStage) Release() {
	defer s.releaseTextures()
	defer s.releasePendingTextures()

	releaseResource(s.downsampleProgram)
	releaseResource(s.downsamplePipeline)
	releaseResource(s.downsampleSampler)
	releaseResource(s.blurProgram)
	releaseResource(s.blurPipeline)
	releaseResource(s.blurSampler)
}

func (s *BloomStage) PreRender(width, height uint32) {
	// Resize candidates are prepared and committed by the renderer.
}

func (s *BloomStage) PrepareResize(width, height uint32) error {
	targetWidth := max(1, width/2)
	targetHeight := max(1, height/2)
	if s.framebufferWidth == targetWidth && s.framebufferHeight == targetHeight &&
		s.pendingPingTexture == nil && s.pendingPongTexture == nil {
		return nil
	}

	pingTexture := s.createBloomTexture("Bloom Ping Texture", targetWidth, targetHeight)
	if pingTexture == nil {
		return errResourceAllocationFailed
	}
	pingFramebuffer := s.createBloomFramebuffer("Bloom Ping Framebuffer", pingTexture)
	if pingFramebuffer == nil {
		releaseResource(pingTexture)
		return errResourceAllocationFailed
	}
	pongTexture := s.createBloomTexture("Bloom Pong Texture", targetWidth, targetHeight)
	if pongTexture == nil {
		releaseResource(pingFramebuffer)
		releaseResource(pingTexture)
		return errResourceAllocationFailed
	}
	pongFramebuffer := s.createBloomFramebuffer("Bloom Pong Framebuffer", pongTexture)
	if pongFramebuffer == nil {
		releaseResource(pongTexture)
		releaseResource(pingFramebuffer)
		releaseResource(pingTexture)
		return errResourceAllocationFailed
	}

	s.releasePendingTextures()
	s.pendingFramebufferWidth = targetWidth
	s.pendingFramebufferHeight = targetHeight
	s.pendingPingFramebuffer = pingFramebuffer
	s.pendingPingTexture = pingTexture
	s.pendingPongFramebuffer = pongFramebuffer
	s.pendingPongTexture = pongTexture
	return nil
}

func (s *BloomStage) CommitResize() {
	if s.pendingPingFramebuffer == nil || s.pendingPongFramebuffer == nil {
		return
	}
	releaseResource(s.pingFramebuffer)
	releaseResource(s.pingTexture)
	releaseResource(s.pongFramebuffer)
	releaseResource(s.pongTexture)

	s.framebufferWidth = s.pendingFramebufferWidth
	s.framebufferHeight = s.pendingFramebufferHeight
	s.pingFramebuffer = s.pendingPingFramebuffer
	s.pingTexture = s.pendingPingTexture
	s.pongFramebuffer = s.pendingPongFramebuffer
	s.pongTexture = s.pendingPongTexture

	s.pendingPingFramebuffer = nil
	s.pendingPingTexture = nil
	s.pendingPongFramebuffer = nil
	s.pendingPongTexture = nil
}

func (s *BloomStage) AbortResize() {
	s.releasePendingTextures()
}

func (s *BloomStage) Render(ctx StageContext) {
	defer metric.BeginRegion("bloom").End()

	quadShape := s.data.QuadShape()
	commandBuffer := ctx.CommandBuffer
	uniformBuffer := ctx.UniformBuffer

	// Perform a downsample into the Ping texture
	commandBuffer.BeginRenderPass(render.RenderPassInfo{
		Framebuffer: s.pingFramebuffer,
		Viewport: render.Area{
			Width:  s.framebufferWidth,
			Height: s.framebufferHeight,
		},
		DepthLoadOp:    render.LoadOperationLoad,
		DepthStoreOp:   render.StoreOperationDiscard,
		StencilLoadOp:  render.LoadOperationLoad,
		StencilStoreOp: render.StoreOperationDiscard,
		Colors: [4]render.ColorAttachmentInfo{
			{
				LoadOp:     render.LoadOperationLoad,
				StoreOp:    render.StoreOperationStore,
				ClearValue: [4]float32{0.0, 0.0, 0.0, 0.0},
			},
		},
	})
	commandBuffer.BindPipeline(s.downsamplePipeline)
	commandBuffer.TextureUnit(bloomDownsampleHDRImageSlot, s.inHDRTexture())
	commandBuffer.SamplerUnit(bloomDownsampleHDRImageSlot, s.downsampleSampler)
	commandBuffer.DrawIndexed(0, quadShape.IndexCount(), 1)
	commandBuffer.EndRenderPass()

	// Perform blur passes
	horizontal := float32(1.0)
	for range s.iterations * 2 { // times 2 because we do horizontal and vertical passes
		commandBuffer.BeginRenderPass(render.RenderPassInfo{
			Framebuffer: s.pongFramebuffer,
			Viewport: render.Area{
				Width:  s.framebufferWidth,
				Height: s.framebufferHeight,
			},
			DepthLoadOp:    render.LoadOperationLoad,
			DepthStoreOp:   render.StoreOperationDiscard,
			StencilLoadOp:  render.LoadOperationLoad,
			StencilStoreOp: render.StoreOperationDiscard,
			Colors: [4]render.ColorAttachmentInfo{
				{
					LoadOp:     render.LoadOperationLoad,
					StoreOp:    render.StoreOperationStore,
					ClearValue: [4]float32{0.0, 0.0, 0.0, 0.0},
				},
			},
		})
		commandBuffer.BindPipeline(s.blurPipeline)
		commandBuffer.TextureUnit(bloomBlurSourceImageSlot, s.pingTexture)
		commandBuffer.SamplerUnit(bloomBlurSourceImageSlot, s.blurSampler)
		uniformPlacement := ubo.WriteUniform(uniformBuffer, internal.BloomBlurUniform{
			Horizontal: horizontal,
		})
		commandBuffer.UniformBufferUnit(internal.UniformBufferBindingBloom, uniformPlacement.Buffer, uniformPlacement.Offset, uniformPlacement.Size)
		commandBuffer.DrawIndexed(0, quadShape.IndexCount(), 1)
		commandBuffer.EndRenderPass()

		s.pingFramebuffer, s.pongFramebuffer = s.pongFramebuffer, s.pingFramebuffer
		s.pingTexture, s.pongTexture = s.pongTexture, s.pingTexture
		horizontal = 1.0 - horizontal
	}
}

func (s *BloomStage) PostRender() {
	// Nothing to do here.
}

func (s *BloomStage) allocateTextures(width, height uint32) {
	s.framebufferWidth = width
	s.framebufferHeight = height

	s.pingTexture = s.createBloomTexture("Bloom Ping Texture", width, height)
	if s.pingTexture == nil {
		panic(errResourceAllocationFailed)
	}
	s.pingFramebuffer = s.createBloomFramebuffer("Bloom Ping Framebuffer", s.pingTexture)
	if s.pingFramebuffer == nil {
		releaseResource(s.pingTexture)
		panic(errResourceAllocationFailed)
	}

	s.pongTexture = s.createBloomTexture("Bloom Pong Texture", width, height)
	if s.pongTexture == nil {
		releaseResource(s.pingFramebuffer)
		releaseResource(s.pingTexture)
		panic(errResourceAllocationFailed)
	}
	s.pongFramebuffer = s.createBloomFramebuffer("Bloom Pong Framebuffer", s.pongTexture)
	if s.pongFramebuffer == nil {
		releaseResource(s.pongTexture)
		releaseResource(s.pingFramebuffer)
		releaseResource(s.pingTexture)
		panic(errResourceAllocationFailed)
	}
}

func (s *BloomStage) createBloomTexture(label string, width, height uint32) render.Texture {
	return s.api.CreateColorTexture2D(render.ColorTexture2DInfo{
		Label:           label,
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
}

func (s *BloomStage) createBloomFramebuffer(label string, texture render.Texture) render.Framebuffer {
	return s.api.CreateFramebuffer(render.FramebufferInfo{
		Label: label,
		ColorAttachments: [4]opt.T[render.TextureAttachment]{
			opt.V(render.PlainTextureAttachment(texture)),
		},
	})
}

func (s *BloomStage) releaseTextures() {
	releaseResource(s.pingFramebuffer)
	releaseResource(s.pingTexture)
	releaseResource(s.pongFramebuffer)
	releaseResource(s.pongTexture)
	s.pingFramebuffer = nil
	s.pingTexture = nil
	s.pongFramebuffer = nil
	s.pongTexture = nil
}

func (s *BloomStage) releasePendingTextures() {
	releaseResource(s.pendingPingFramebuffer)
	releaseResource(s.pendingPingTexture)
	releaseResource(s.pendingPongFramebuffer)
	releaseResource(s.pendingPongTexture)
	s.pendingPingFramebuffer = nil
	s.pendingPingTexture = nil
	s.pendingPongFramebuffer = nil
	s.pendingPongTexture = nil
}
