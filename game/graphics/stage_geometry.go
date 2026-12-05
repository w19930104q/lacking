package graphics

import (
	"github.com/mokiat/gog/opt"
	"github.com/mokiat/lacking/debug/metric"
	"github.com/mokiat/lacking/game/graphics/internal"
	"github.com/mokiat/lacking/render"
)

// GeometryStageInput is used to configure a new GeometryStage.
type GeometryStageInput struct {
	AlbedoMetallicTexture  StageTextureParameter
	NormalRoughnessTexture StageTextureParameter
	DepthTexture           StageTextureParameter
}

func newGeometryStage(api render.API, meshRenderer *meshRenderer, input GeometryStageInput) *GeometryStage {
	return &GeometryStage{
		api:          api,
		meshRenderer: meshRenderer,
		input:        input,
	}
}

var _ Stage = (*GeometryStage)(nil)

// GeometryStage is a render stage that renders the geometry of the scene.
type GeometryStage struct {
	api          render.API
	meshRenderer *meshRenderer
	input        GeometryStageInput

	albedoMetallicTexture  render.Texture
	normalRoughnessTexture render.Texture
	depthTexture           render.Texture
	framebuffer            render.Framebuffer

	pendingAlbedoMetallicTexture  render.Texture
	pendingNormalRoughnessTexture render.Texture
	pendingDepthTexture           render.Texture
	pendingFramebuffer            render.Framebuffer
}

func (s *GeometryStage) Allocate() {
	s.allocateFramebuffer()
}

func (s *GeometryStage) Release() {
	defer s.releaseFramebuffer()
	defer s.releasePendingFramebuffer()
}

func (s *GeometryStage) PreRender(width, height uint32) {
	// Framebuffer candidates are prepared and committed by the renderer.
}

func (s *GeometryStage) PrepareResize(width, height uint32) error {
	albedoMetallicTexture := s.input.AlbedoMetallicTexture()
	normalRoughnessTexture := s.input.NormalRoughnessTexture()
	depthTexture := s.input.DepthTexture()
	if albedoMetallicTexture == s.albedoMetallicTexture &&
		normalRoughnessTexture == s.normalRoughnessTexture &&
		depthTexture == s.depthTexture &&
		s.pendingFramebuffer == nil {
		return nil
	}
	framebuffer := s.api.CreateFramebuffer(render.FramebufferInfo{
		Label: "Geometry Framebuffer",
		ColorAttachments: [4]opt.T[render.TextureAttachment]{
			opt.V(render.PlainTextureAttachment(albedoMetallicTexture)),
			opt.V(render.PlainTextureAttachment(normalRoughnessTexture)),
		},
		DepthAttachment: opt.V(render.PlainTextureAttachment(depthTexture)),
	})
	if framebuffer == nil {
		return errResourceAllocationFailed
	}
	releaseResource(s.pendingFramebuffer)
	s.pendingAlbedoMetallicTexture = albedoMetallicTexture
	s.pendingNormalRoughnessTexture = normalRoughnessTexture
	s.pendingDepthTexture = depthTexture
	s.pendingFramebuffer = framebuffer
	return nil
}

func (s *GeometryStage) CommitResize() {
	if s.pendingFramebuffer == nil {
		return
	}
	releaseResource(s.framebuffer)
	s.albedoMetallicTexture = s.pendingAlbedoMetallicTexture
	s.normalRoughnessTexture = s.pendingNormalRoughnessTexture
	s.depthTexture = s.pendingDepthTexture
	s.framebuffer = s.pendingFramebuffer
	s.releasePendingFramebuffer()
}

func (s *GeometryStage) AbortResize() {
	s.releasePendingFramebuffer()
}

func (s *GeometryStage) Render(ctx StageContext) {
	defer metric.BeginRegion("geometry").End()

	commandBuffer := ctx.CommandBuffer
	commandBuffer.BeginRenderPass(render.RenderPassInfo{
		Framebuffer: s.framebuffer,
		Viewport: render.Area{
			Width:  s.albedoMetallicTexture.Width(),
			Height: s.albedoMetallicTexture.Height(),
		},
		DepthLoadOp:     render.LoadOperationClear,
		DepthStoreOp:    render.StoreOperationStore,
		DepthClearValue: 1.0,
		StencilLoadOp:   render.LoadOperationLoad,
		StencilStoreOp:  render.StoreOperationDiscard,
		Colors: [4]render.ColorAttachmentInfo{
			{
				LoadOp:     render.LoadOperationClear,
				StoreOp:    render.StoreOperationStore,
				ClearValue: [4]float32{0.0, 0.0, 0.0, 1.0},
			},
			{
				LoadOp:     render.LoadOperationClear,
				StoreOp:    render.StoreOperationStore,
				ClearValue: [4]float32{0.0, 0.0, 1.0, 0.0},
			},
			{
				LoadOp:     render.LoadOperationClear,
				StoreOp:    render.StoreOperationStore,
				ClearValue: [4]float32{0.0, 0.0, 0.0, 1.0},
			},
		},
	})
	s.meshRenderer.DiscardRenderItems()
	for _, mesh := range ctx.VisibleMeshes {
		s.meshRenderer.QueueMeshRenderItems(ctx, mesh, internal.MeshRenderPassTypeGeometry)
	}
	for _, meshIndex := range ctx.VisibleStaticMeshIndices {
		staticMesh := &ctx.Scene.staticMeshes[meshIndex]
		s.meshRenderer.QueueStaticMeshRenderItems(ctx, staticMesh, internal.MeshRenderPassTypeGeometry)
	}
	s.meshRenderer.Render(ctx)
	commandBuffer.EndRenderPass()
}

func (s *GeometryStage) PostRender() {
	// Nothing to do here.
}

func (s *GeometryStage) allocateFramebuffer() {
	s.albedoMetallicTexture = s.input.AlbedoMetallicTexture()
	s.normalRoughnessTexture = s.input.NormalRoughnessTexture()
	s.depthTexture = s.input.DepthTexture()

	framebuffer := s.api.CreateFramebuffer(render.FramebufferInfo{
		Label: "Geometry Framebuffer",
		ColorAttachments: [4]opt.T[render.TextureAttachment]{
			opt.V(render.PlainTextureAttachment(s.albedoMetallicTexture)),
			opt.V(render.PlainTextureAttachment(s.normalRoughnessTexture)),
		},
		DepthAttachment: opt.V(render.PlainTextureAttachment(s.depthTexture)),
	})
	if framebuffer == nil {
		panic(errResourceAllocationFailed)
	}
	s.framebuffer = framebuffer
}

func (s *GeometryStage) releaseFramebuffer() {
	releaseResource(s.framebuffer)
	s.framebuffer = nil
}

func (s *GeometryStage) releasePendingFramebuffer() {
	releaseResource(s.pendingFramebuffer)
	s.pendingFramebuffer = nil
	s.pendingAlbedoMetallicTexture = nil
	s.pendingNormalRoughnessTexture = nil
	s.pendingDepthTexture = nil
}
