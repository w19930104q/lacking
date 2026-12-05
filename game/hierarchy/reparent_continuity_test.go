package hierarchy_test

import (
	"math"
	"testing"

	"github.com/mokiat/gomath/dprec"
	"github.com/mokiat/lacking/game/hierarchy"
)

func reparentMatrixApprox(actual, expected dprec.Mat4) bool {
	const tolerance = 1e-5
	return math.Abs(actual.M11-expected.M11) < tolerance &&
		math.Abs(actual.M12-expected.M12) < tolerance &&
		math.Abs(actual.M13-expected.M13) < tolerance &&
		math.Abs(actual.M14-expected.M14) < tolerance &&
		math.Abs(actual.M21-expected.M21) < tolerance &&
		math.Abs(actual.M22-expected.M22) < tolerance &&
		math.Abs(actual.M23-expected.M23) < tolerance &&
		math.Abs(actual.M24-expected.M24) < tolerance &&
		math.Abs(actual.M31-expected.M31) < tolerance &&
		math.Abs(actual.M32-expected.M32) < tolerance &&
		math.Abs(actual.M33-expected.M33) < tolerance &&
		math.Abs(actual.M34-expected.M34) < tolerance &&
		math.Abs(actual.M41-expected.M41) < tolerance &&
		math.Abs(actual.M42-expected.M42) < tolerance &&
		math.Abs(actual.M43-expected.M43) < tolerance &&
		math.Abs(actual.M44-expected.M44) < tolerance
}

func reparentVecApprox(actual, expected dprec.Vec3) bool {
	const tolerance = 1e-5
	return math.Abs(actual.X-expected.X) < tolerance &&
		math.Abs(actual.Y-expected.Y) < tolerance &&
		math.Abs(actual.Z-expected.Z) < tolerance
}

// TestConsecutiveReparentingKeepsVisiblePoseContinuous reproduces a weapon
// being moved between several animated hand sockets in rapid succession.
func TestConsecutiveReparentingKeepsVisiblePoseContinuous(t *testing.T) {
	scene := hierarchy.NewScene()
	nodes := scene.Nodes()

	character := nodes.CreateHandle()
	rightHand := nodes.CreateHandle()
	leftHand := nodes.CreateHandle()
	thirdHand := nodes.CreateHandle()
	character.AttachChild(rightHand, false)
	character.AttachChild(leftHand, false)
	character.AttachChild(thirdHand, false)

	rightHand.SetPosition(dprec.NewVec3(10.0, 0.0, 0.0))
	rightHand.SetRotation(dprec.RotationQuat(dprec.Degrees(90.0), dprec.NewVec3(0.0, 1.0, 0.0)))
	leftHand.SetPosition(dprec.NewVec3(-10.0, 2.0, 0.0))
	leftHand.SetRotation(dprec.RotationQuat(dprec.Degrees(-90.0), dprec.NewVec3(0.0, 1.0, 0.0)))
	thirdHand.SetPosition(dprec.NewVec3(30.0, 0.0, 5.0))

	weapon := nodes.CreateHandle()
	rightHand.AttachChild(weapon, false)
	weapon.SetTRS(
		dprec.NewVec3(0.0, 0.0, 1.0),
		dprec.IdentityQuat(),
		dprec.NewVec3(1.0, 1.0, 1.0),
	)

	blade := nodes.CreateHandle()
	weapon.AttachChild(blade, false)
	blade.SetPosition(dprec.NewVec3(0.0, 1.0, 0.0))

	// The runtime attachment has not yet had a fixed step, so the interpolation
	// baselines are still identity matrices. The reparent operation itself
	// must establish a continuous baseline instead of exposing the origin.
	weaponBefore := weapon.AbsoluteMatrix()
	bladeBefore := blade.AbsoluteMatrix()

	nodes.AttachChild(leftHand.ID(), weapon.ID(), true)
	nodes.AttachChild(thirdHand.ID(), weapon.ID(), true)

	if parent := nodes.Parent(weapon.ID()); parent != thirdHand.ID() {
		t.Fatalf("weapon parent = %v, want third hand %v", parent, thirdHand.ID())
	}
	if actual := weapon.AbsoluteMatrix(); !reparentMatrixApprox(actual, weaponBefore) {
		t.Fatalf("weapon current world changed after consecutive reparenting:\nactual=%+v\nwant=%+v", actual, weaponBefore)
	}
	if actual := blade.AbsoluteMatrix(); !reparentMatrixApprox(actual, bladeBefore) {
		t.Fatalf("blade current world changed after consecutive reparenting:\nactual=%+v\nwant=%+v", actual, bladeBefore)
	}

	for _, fraction := range []float64{0.0, 0.25, 0.5, 0.75, 1.0} {
		if actual := weapon.InterpolatedAbsoluteMatrix(fraction); !reparentMatrixApprox(actual, weaponBefore) {
			t.Fatalf("weapon interpolation at %.2f jumped away from continuous pose:\nactual=%+v\nwant=%+v", fraction, actual, weaponBefore)
		}
		if actual := blade.InterpolatedAbsoluteMatrix(fraction); !reparentMatrixApprox(actual, bladeBefore) {
			t.Fatalf("blade interpolation at %.2f jumped away from continuous pose:\nactual=%+v\nwant=%+v", fraction, actual, bladeBefore)
		}
	}

	// The stored local coordinates remain relative to the new parent. The
	// public matrix composition must agree with the preserved world matrix.
	composed := dprec.Mat4Prod(weapon.ReferenceMatrix(), weapon.Matrix())
	if actual := weapon.AbsoluteMatrix(); !reparentMatrixApprox(composed, actual) {
		t.Fatalf("local coordinates are not compatible with new parent:\ncomposed=%+v\nworld=%+v", composed, actual)
	}

	// The next fixed step resumes ordinary interpolation from the attachment
	// pose toward the moving new hand.
	scene.AdvanceStep()
	thirdHand.SetPosition(dprec.NewVec3(33.0, 0.0, 5.0))

	expectedNextOrigin := weaponBefore.Translation()
	if actual := weapon.InterpolatedAbsoluteMatrix(0.0).Translation(); !reparentVecApprox(actual, expectedNextOrigin) {
		t.Fatalf("next-step interpolation origin = %v, want attachment pose %v", actual, expectedNextOrigin)
	}
	expectedNextCurrent := dprec.Vec3Sum(expectedNextOrigin, dprec.NewVec3(3.0, 0.0, 0.0))
	if actual := weapon.AbsoluteMatrix().Translation(); !reparentVecApprox(actual, expectedNextCurrent) {
		t.Fatalf("moved new-hand weapon world = %v, want %v", actual, expectedNextCurrent)
	}

	// Unequipping preserves the current world pose and removes the parent
	// driver. Moving every former socket and the character root afterwards must
	// not move the weapon or its child.
	weapon.Detach(true)
	detachedWeapon := weapon.AbsoluteMatrix()
	detachedBlade := blade.AbsoluteMatrix()

	thirdHand.SetPosition(dprec.NewVec3(100.0, 0.0, 0.0))
	leftHand.SetPosition(dprec.NewVec3(-100.0, 2.0, 0.0))
	rightHand.SetPosition(dprec.NewVec3(1000.0, 0.0, 0.0))
	character.SetPosition(dprec.NewVec3(5.0, 7.0, 9.0))

	if actual := weapon.AbsoluteMatrix(); !reparentMatrixApprox(actual, detachedWeapon) {
		t.Fatalf("detached weapon followed an old parent:\nactual=%+v\nwant=%+v", actual, detachedWeapon)
	}
	if actual := blade.AbsoluteMatrix(); !reparentMatrixApprox(actual, detachedBlade) {
		t.Fatalf("detached blade followed an old parent:\nactual=%+v\nwant=%+v", actual, detachedBlade)
	}

	// Re-attaching through the unchanged interface makes the new socket drive
	// the weapon again.
	rightHand.AttachChild(weapon, true)
	attachedWeapon := weapon.AbsoluteMatrix()
	rightHand.SetPosition(dprec.Vec3Sum(rightHand.Position(), dprec.NewVec3(1.0, 0.0, 0.0)))
	expectedFollow := dprec.Vec3Sum(attachedWeapon.Translation(), dprec.NewVec3(1.0, 0.0, 0.0))
	if actual := weapon.AbsoluteMatrix().Translation(); !reparentVecApprox(actual, expectedFollow) {
		t.Fatalf("reattached weapon did not follow new hand: actual=%v before=%v", actual, attachedWeapon.Translation())
	}
}

// TestConsecutiveReparentingDoesNotAccumulateTransformDrift repeats the same
// rapid socket switches and checks that preservation remains exact enough
// across many operations.
func TestConsecutiveReparentingDoesNotAccumulateTransformDrift(t *testing.T) {
	scene := hierarchy.NewScene()
	nodes := scene.Nodes()

	sockets := make([]hierarchy.NodeHandle, 3)
	for i := range sockets {
		sockets[i] = nodes.CreateHandle()
		sockets[i].SetPosition(dprec.NewVec3(float64(i*10), float64(i), float64(i*3)))
	}

	weapon := nodes.CreateHandle()
	sockets[0].AttachChild(weapon, false)
	weapon.SetPosition(dprec.NewVec3(0.25, 0.5, 0.75))

	expected := weapon.AbsoluteMatrix()
	for i := 0; i < 30; i++ {
		target := sockets[(i+1)%len(sockets)]
		nodes.AttachChild(target.ID(), weapon.ID(), true)

		actual := weapon.AbsoluteMatrix()
		if !reparentMatrixApprox(actual, expected) {
			t.Fatalf("reparent %d drifted:\nactual=%+v\nwant=%+v", i, actual, expected)
		}
		if interpolated := weapon.InterpolatedAbsoluteMatrix(0.0); !reparentMatrixApprox(interpolated, expected) {
			t.Fatalf("reparent %d interpolation baseline drifted:\nactual=%+v\nwant=%+v", i, interpolated, expected)
		}
	}
}

// TestPreserveIndependentAlignsInterpolationBaseline checks the same continuity
// rule when a node switches between parent-relative and independent frames.
func TestPreserveIndependentAlignsInterpolationBaseline(t *testing.T) {
	scene := hierarchy.NewScene()
	nodes := scene.Nodes()

	parent := nodes.CreateHandle()
	parent.SetPosition(dprec.NewVec3(10.0, 0.0, 0.0))

	child := nodes.CreateHandle()
	parent.AttachChild(child, false)
	child.SetPosition(dprec.NewVec3(1.0, 0.0, 0.0))

	before := child.AbsoluteMatrix()
	child.SetIndependent(true, true)

	if actual := child.InterpolatedAbsoluteMatrix(0.0); !reparentMatrixApprox(actual, before) {
		t.Fatalf("independent switch interpolation baseline changed:\nactual=%+v\nwant=%+v", actual, before)
	}
	if got := child.Position(); !reparentVecApprox(got, dprec.NewVec3(11.0, 0.0, 0.0)) {
		t.Fatalf("independent local position = %v, want preserved world position (11,0,0)", got)
	}

	parent.SetPosition(dprec.NewVec3(20.0, 0.0, 0.0))
	if got := child.AbsoluteMatrix().Translation(); !reparentVecApprox(got, dprec.NewVec3(11.0, 0.0, 0.0)) {
		t.Fatalf("independent child followed parent: got %v, want (11,0,0)", got)
	}

	child.SetIndependent(false, true)
	if actual := child.InterpolatedAbsoluteMatrix(0.0); !reparentMatrixApprox(actual, dprec.TRSMat4(
		dprec.NewVec3(11.0, 0.0, 0.0),
		dprec.IdentityQuat(),
		dprec.NewVec3(1.0, 1.0, 1.0),
	)) {
		t.Fatalf("dependent restore interpolation baseline changed: %+v", actual)
	}
	if got := child.AbsoluteMatrix().Translation(); !reparentVecApprox(got, dprec.NewVec3(11.0, 0.0, 0.0)) {
		t.Fatalf("restored dependent world = %v, want (11,0,0)", got)
	}
}
