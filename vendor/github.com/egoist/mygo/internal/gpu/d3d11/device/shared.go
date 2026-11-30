//go:build windows

package device

import (
	"sync"
	"syscall"
	"unsafe"
)

// Lease keeps a D3D11 device and its immediate context alive. A hardware
// device is shared by the native renderer and the Windows compositor.
// Software devices are independent.
type Lease struct {
	Device, Context uintptr
	Software        bool
	refs            int
}

var hardwarePool struct {
	sync.Mutex
	current *Lease
}

// Acquire borrows the current hardware device or makes one. If the GPU
// cannot make a device, it creates an independent WARP device.
func Acquire() (*Lease, error) {
	d, err := AcquireOnGPU()
	if err == nil {
		return d, nil
	}
	return AcquireWARP()
}

// AcquireWARP makes an independent device on Windows' software rasterizer.
func AcquireWARP() (*Lease, error) {
	dev, ctx, _, err := create(0, warp)
	if err != nil {
		return nil, err
	}
	return newLease(dev, ctx, true), nil
}

// AcquireOnGPU borrows the current hardware device or makes one, without a
// software fallback. Removed devices stay alive until their borrowers exit.
func AcquireOnGPU() (*Lease, error) {
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	const getDeviceRemovedReason = 39 // ID3D11Device
	if d := hardwarePool.current; d != nil {
		if int32(deviceCall(d.Device, getDeviceRemovedReason)) >= 0 {
			d.refs++
			return d, nil
		}
		hardwarePool.current = nil
	}
	dev, ctx, err := NewOnGPU()
	if err != nil {
		return nil, err
	}
	d := newLease(dev, ctx, false)
	hardwarePool.current = d
	return d, nil
}

// Invalidate retires a device when a borrower sees the device removal.
func (d *Lease) Invalidate() {
	if d == nil {
		return
	}
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	if hardwarePool.current == d {
		hardwarePool.current = nil
	}
}

// Replaced reports whether the shared hardware device was retired, including
// when another borrower detected its removal. A WARP device is independent.
func (d *Lease) Replaced() bool {
	if d == nil || d.Software {
		return false
	}
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	return hardwarePool.current != d
}

// Release drops the borrower's reference, freeing the device with the last.
func (d *Lease) Release() {
	if d == nil {
		return
	}
	hardwarePool.Lock()
	defer hardwarePool.Unlock()
	if d.refs <= 0 {
		return
	}
	if d.refs--; d.refs != 0 {
		return
	}
	if hardwarePool.current == d {
		hardwarePool.current = nil
	}
	const release = 2 // IUnknown
	deviceCall(d.Context, release)
	deviceCall(d.Device, release)
	d.Context, d.Device = 0, 0
}

func newLease(dev, ctx uintptr, software bool) *Lease {
	// The immediate context is used on the UI thread, and DXGI can present or
	// resize a swap chain on another thread. Serialize those native calls.
	iid := struct {
		a    uint32
		b, c uint16
		d    [8]byte
	}{0x9b7e4e00, 0x342c, 0x4106, [8]byte{0xa1, 0x9f, 0x4f, 0x27, 0x04, 0xf6, 0x89, 0xf0}} // IID_ID3D10Multithread
	var mt uintptr
	const queryInterface, release, setMultithreadProtected = 0, 2, 5
	if int32(deviceCall(dev, queryInterface, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&mt)))) >= 0 {
		deviceCall(mt, setMultithreadProtected, 1)
		deviceCall(mt, release)
	}
	return &Lease{Device: dev, Context: ctx, Software: software, refs: 1}
}

// Keep Go storage passed as a COM out-parameter alive until the call returns.
//
//go:uintptrescapes
func deviceCall(object uintptr, slot uintptr, args ...uintptr) uintptr {
	vtable := *(*uintptr)(unsafe.Pointer(object))
	method := *(*uintptr)(unsafe.Pointer(vtable + slot*unsafe.Sizeof(object)))
	result, _, _ := syscall.SyscallN(method, append([]uintptr{object}, args...)...)
	return result
}
