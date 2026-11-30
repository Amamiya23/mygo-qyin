//go:build windows

package d3d11

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/internal/gpu/d3d11/device"
)

// A compositor that notices device loss first retires the renderer's lease,
// and the old renderer cannot free the hardware that replaced it.
func TestCompositorRetiresSharedHardware(t *testing.T) {
	compositor, err := device.AcquireOnGPU()
	if err != nil {
		t.Skipf("cannot create a hardware D3D11 device: %v", err)
	}
	defer compositor.Release()

	old, err := acquireDevice()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if old != nil {
			releaseDevice(old)
		}
	}()
	if old.device != compositor.Device || old.ctx != compositor.Context {
		t.Fatal("renderer and compositor did not share their hardware device and context")
	}

	compositor.Invalidate()
	next, err := device.AcquireOnGPU()
	if err != nil {
		t.Fatal(err)
	}
	defer next.Release()
	if next.Device == compositor.Device || !old.replaced() {
		t.Fatal("renderer did not see the compositor replace the hardware device")
	}

	// Even before the retired renderer releases old, a new acquireDevice must
	// adopt the replacement hardware rather than handing old back out.
	newRenderer, err := acquireDevice()
	if err != nil {
		t.Fatal(err)
	}
	defer releaseDevice(newRenderer)
	if newRenderer == old || newRenderer.device != next.Device || newRenderer.ctx != next.Context || newRenderer.replaced() {
		t.Fatal("acquireDevice returned the retired hardware device")
	}

	releaseDevice(old)
	old = nil
	if newRenderer.replaced() {
		t.Fatal("releasing the retired renderer dropped the new shared hardware device")
	}
}

// WARP can draw when hardware acquisition fails, and renderers switch to the
// compositor's hardware when it becomes available again.
func TestWARPRendererReusesHardwareOnRecovery(t *testing.T) {
	compositor, err := device.AcquireOnGPU()
	if err != nil {
		t.Skipf("cannot create a hardware D3D11 device: %v", err)
	}
	defer compositor.Release()
	savedNew, savedGPU := newDevice, newDeviceOnGPU
	defer func() { newDevice, newDeviceOnGPU = savedNew, savedGPU }()
	newDevice = device.AcquireWARP
	newDeviceOnGPU = func() (*device.Lease, error) { return nil, errors.New("hardware unavailable") }

	softwareCompositor, err := device.AcquireWARP()
	if err != nil {
		t.Fatal(err)
	}
	defer softwareCompositor.Release()
	software, err := acquireDevice()
	if err != nil {
		t.Fatal(err)
	}
	defer releaseDevice(software)
	if !software.warp || software.device == softwareCompositor.Device {
		t.Fatal("compositor and renderer must get independent WARP devices")
	}
	another, err := acquireDevice()
	if err != nil {
		t.Fatal(err)
	}
	defer releaseDevice(another)
	if another != software {
		t.Fatal("renderers did not share their WARP resources")
	}

	newDeviceOnGPU = savedGPU
	hardware, err := acquireDevice()
	if err != nil {
		t.Fatal(err)
	}
	defer releaseDevice(hardware)
	if hardware.warp || hardware.device != compositor.Device || !software.replaced() {
		t.Fatal("renderer did not replace WARP with the compositor's hardware device")
	}
}

// Releasing a nil lease or releasing a lease more than once is a no-op and
// does not panic or underflow the reference count.
func TestLeaseReleaseIdempotent(t *testing.T) {
	var nilLease *device.Lease
	nilLease.Invalidate()
	if nilLease.Replaced() {
		t.Fatal("nil lease reported replaced")
	}
	nilLease.Release()

	warp, err := device.AcquireWARP()
	if err != nil {
		t.Skipf("cannot create a WARP D3D11 device: %v", err)
	}
	warp.Release()
	warp.Release()
}
