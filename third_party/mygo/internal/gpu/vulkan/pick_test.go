//go:build linux && !android && (amd64 || arm64)

package vulkan

import (
	"errors"
	"strings"
	"testing"
)

// TestPickDeviceFollowsVulkanOrder checks that the renderer draws on the
// first GPU Vulkan lists, the one GTK's Vulkan renderer composites with,
// whatever its kind: on a laptop whose loader lists its NVIDIA GPU first,
// a frame drawn on the Intel one crosses GPUs, which crashed GTK (#2981).
func TestPickDeviceFollowsVulkanOrder(t *testing.T) {
	devices := func() []*candidate {
		return []*candidate{
			{index: 0, name: "llvmpipe (LLVM 19.1.7, 256 bits)", kind: physicalDeviceTypeCPU},
			{index: 1, name: "NVIDIA GeForce RTX 3060 Laptop GPU", kind: physicalDeviceTypeDiscrete},
			{index: 2, name: "Intel(R) Graphics (ADL GT2)", kind: physicalDeviceTypeIntegrated},
		}
	}
	for _, tc := range []struct {
		name     string
		cands    []*candidate
		pick     string
		software bool
		want     int // the index picked, or -1 for ErrNoGPU
	}{
		{name: "discrete listed first", cands: devices()[1:], want: 1},
		{name: "integrated listed first", cands: []*candidate{devices()[2], devices()[1]}, want: 2},
		{name: "a CPU listed first", cands: devices(), want: 1},
		{name: "a CPU listed first, with software", cands: devices(), software: true, want: 1},
		{name: "a CPU alone", cands: devices()[:1], want: -1},
		{name: "a CPU alone, with software", cands: devices()[:1], software: true, want: 0},
		{name: "the first unusable", cands: func() []*candidate {
			c := devices()[1:]
			c[0].usable = "no dynamic rendering"
			return c
		}(), want: 2},
		{name: "by name", cands: devices(), pick: "intel", want: 2},
		{name: "by index", cands: devices(), pick: "2", want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := pickDevice(tc.cands, tc.pick, tc.software)
			if tc.want < 0 {
				if !errors.Is(err, ErrNoGPU) {
					t.Fatalf("pickDevice = %v, %v; want ErrNoGPU", c, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.index != tc.want {
				t.Errorf("picked device %d (%s), want %d", c.index, c.name, tc.want)
			}
		})
	}
	if _, err := pickDevice(devices(), "radeon", false); err == nil || errors.Is(err, ErrNoGPU) {
		t.Errorf("pickDevice of a device none is named = %v, want an error naming MYGO_GPU_DEVICE", err)
	}
	nonConf := []*candidate{{index: 0, name: "Intel(R) HD Graphics 4600 (HSW GT2)", kind: physicalDeviceTypeIntegrated, usable: "driver is not Vulkan-conformant"}}
	if _, err := pickDevice(nonConf, "", false); !errors.Is(err, ErrNoGPU) || !strings.Contains(err.Error(), "driver is not Vulkan-conformant") {
		t.Errorf("pickDevice of non-conformant GPU = %v, want ErrNoGPU with reason", err)
	}
}

func TestNonConformantHasvk(t *testing.T) {
	for _, tc := range []struct {
		name string
		drv  physicalDeviceDriverProperties
		want bool
	}{
		{name: "Intel Mesa hasvk 0.0.0.0", drv: physicalDeviceDriverProperties{driverID: 6}, want: true},
		{name: "Intel Mesa anv conformant", drv: physicalDeviceDriverProperties{driverID: 6, conformanceVersion: [4]byte{1, 3, 7, 0}}, want: false},
		{name: "other non-conformant driver (e.g. PanVK)", drv: physicalDeviceDriverProperties{driverID: 23}, want: false},
		{name: "NVIDIA conformant", drv: physicalDeviceDriverProperties{driverID: 4, conformanceVersion: [4]byte{1, 4, 1, 3}}, want: false},
		{name: "unpopulated", drv: physicalDeviceDriverProperties{}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nonConformantHasvk(&tc.drv); got != tc.want {
				t.Errorf("nonConformantHasvk = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRendererTimedOutOnDeviceLost(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    Renderer
		want bool
	}{
		{name: "device lost", r: Renderer{err: &vkError{"vkWaitForFences", vkErrorDeviceLost}}, want: true},
		{name: "other vk error", r: Renderer{err: &vkError{"vkAllocateMemory", -1}}, want: false},
		{name: "no error", r: Renderer{}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.r.TimedOut(); got != tc.want {
				t.Errorf("TimedOut() = %v, want %v", got, tc.want)
			}
		})
	}
}
