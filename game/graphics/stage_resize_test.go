package graphics

import "testing"

func TestForwardSourceResizeKeepsPreviousTextureWhenReplacementFails(t *testing.T) {
	api := newResourceTrackingAPI()
	stage := newForwardSourceStage(api)
	stage.Allocate()
	originalTexture := stage.hdrTexture

	api.failNextColorTexture = true
	if err := stage.PrepareResize(800, 600); err == nil {
		t.Fatal("expected resize preparation to fail")
	}

	if stage.HDRTexture() != originalTexture {
		t.Fatal("previous texture must remain active after failed resize")
	}
	if stage.framebufferWidth != 32 || stage.framebufferHeight != 32 {
		t.Fatalf("active size = (%d, %d), want previous size (32, 32)", stage.framebufferWidth, stage.framebufferHeight)
	}

	if err := stage.PrepareResize(800, 600); err != nil {
		t.Fatalf("resize preparation failed: %v", err)
	}
	if stage.HDRTexture() == originalTexture || stage.HDRTexture() == nil {
		t.Fatal("prepared texture must be visible to dependent stages before commit")
	}
	if stage.framebufferWidth != 32 || stage.framebufferHeight != 32 {
		t.Fatalf("active size = (%d, %d), want previous size until commit", stage.framebufferWidth, stage.framebufferHeight)
	}

	pendingTexture := stage.HDRTexture()
	stage.CommitResize()
	if stage.HDRTexture() != pendingTexture {
		t.Fatal("committed texture must match the prepared texture")
	}
	if stage.HDRTexture() == originalTexture || stage.HDRTexture() == nil {
		t.Fatal("new texture must become active after resize commit")
	}
	if stage.framebufferWidth != 800 || stage.framebufferHeight != 600 {
		t.Fatalf("active size = (%d, %d), want (800, 600)", stage.framebufferWidth, stage.framebufferHeight)
	}

	activeTexture := stage.HDRTexture()
	stage.Release()
	if !api.released[&activeTexture.(*testTexture).resource.resourceTrackingHandle] {
		t.Fatal("active texture was not released")
	}
	if !api.released[&originalTexture.(*testTexture).resource.resourceTrackingHandle] {
		t.Fatal("previous texture was not released")
	}
}

func TestBloomResizeKeepsPreviousFramebuffersWhenReplacementFails(t *testing.T) {
	api := newResourceTrackingAPI()
	stage := &BloomStage{api: api}
	stage.allocateTextures(1, 1)
	originalPing := stage.pingTexture
	originalPong := stage.pongTexture

	api.failNextFramebuffer = true
	if err := stage.PrepareResize(800, 600); err == nil {
		t.Fatal("expected resize preparation to fail")
	}

	if stage.BloomTexture() != originalPing || stage.pongTexture != originalPong {
		t.Fatal("previous bloom textures must remain active after failed resize")
	}
	if stage.framebufferWidth != 1 || stage.framebufferHeight != 1 {
		t.Fatalf("active bloom size = (%d, %d), want previous size (1, 1)", stage.framebufferWidth, stage.framebufferHeight)
	}

	stage.Release()
	if !api.released[&originalPing.(*testTexture).resource.resourceTrackingHandle] || !api.released[&originalPong.(*testTexture).resource.resourceTrackingHandle] {
		t.Fatal("previous bloom textures were not released")
	}
}

func TestResizePreparationRollsBackAllCandidates(t *testing.T) {
	api := newResourceTrackingAPI()
	depthStage := newDepthSourceStage(api)
	colorStage := newForwardSourceStage(api)
	renderer := newRenderer(api, nil, []Stage{depthStage, colorStage})
	depthStage.Allocate()
	colorStage.Allocate()
	originalDepth := depthStage.depthTexture
	originalColor := colorStage.hdrTexture

	api.failNextColorTexture = true
	renderer.Render(nil, NewViewport(0, 0, 800, 600), &Scene{}, &Camera{})

	if depthStage.DepthTexture() != originalDepth || colorStage.HDRTexture() != originalColor {
		t.Fatal("all stages must retain their previous resources after a failed resize")
	}
	if depthStage.pendingDepth != nil || colorStage.pendingHDR != nil {
		t.Fatal("candidate resources must be rolled back after a failed resize")
	}
}
