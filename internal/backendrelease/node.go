package backendrelease

import (
	"runtime"

	"tensors-router/internal/hardware"
)

type Node struct {
	OS              string
	Architecture    string
	Accelerator     string
	CUDAVersion     string
	ROCmVersion     string
	VulkanAvailable bool
}

func NodeFromHardware(info hardware.Info) Node {
	return Node{
		OS:              runtime.GOOS,
		Architecture:    runtime.GOARCH,
		Accelerator:     info.GPUBackend,
		CUDAVersion:     info.CUDAVersion,
		ROCmVersion:     info.ROCmVersion,
		VulkanAvailable: info.VulkanAvailable,
	}
}

func (node Node) platform() string {
	return node.OS + "/" + node.Architecture
}

func (node Node) wantedAccelerator() string {
	if node.Accelerator != "" && node.Accelerator != hardware.GPUBackendUnknown {
		return node.Accelerator
	}
	return acceleratorWhenUnnamed(node.OS)
}
