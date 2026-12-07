//go:build linux && !android && (amd64 || arm64)

package vulkan

import "testing"

// TestTransientImagesRetireWithSubmission checks that retiring a mask removes it from the cache but leaves the image alive for in-flight frames.
func TestTransientImagesRetireWithSubmission(t *testing.T) {
	retired := &vkImage{img: 1}
	const retiredID, usedID, ordinaryID = 1, 2, 3
	r := Renderer{frame: 8, slot: 1, images: map[uint64]*texture{
		retiredID:  {im: retired, transient: true, lastFrame: 7},
		usedID:     {transient: true, lastFrame: 8},
		ordinaryID: {lastFrame: 7},
	}}
	last := &r.slots[0]
	last.busy = true
	r.sweepTransient()
	if r.images[retiredID] != nil || r.images[usedID] == nil || r.images[ordinaryID] == nil {
		t.Fatal("sweep should remove only unused transient textures")
	}
	if len(last.garbage) != 1 || last.garbage[0] != retired || retired.img == 0 {
		t.Fatal("the last submission should own the retired image until its fence signals")
	}
}
