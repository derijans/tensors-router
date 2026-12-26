package hardware

import (
	"context"
	"sync"
	"time"
)

const (
	installedRuntimesTTL = 10 * time.Minute
	slowProbeLimit       = 5 * time.Second
)

type installedRuntimes struct {
	rocmRelease string
	vulkanGPU   bool
}

type installedRuntimesDetector func(ctx context.Context, detector Detector, gpuBackend string) installedRuntimes

func detectInstalledRuntimes(ctx context.Context, detector Detector, gpuBackend string) installedRuntimes {
	switch gpuBackend {
	case GPUBackendROCm:
		return installedRuntimes{rocmRelease: detectROCmRelease(ctx, detector), vulkanGPU: detectVulkanGPU(ctx, detector)}
	case GPUBackendCUDA:
		return installedRuntimes{vulkanGPU: detectVulkanGPU(ctx, detector)}
	case GPUBackendVulkan:
		return installedRuntimes{vulkanGPU: true}
	default:
		return installedRuntimes{}
	}
}

func (runtimes installedRuntimes) addTo(info Info) Info {
	info.ROCmVersion = runtimes.rocmRelease
	info.VulkanAvailable = runtimes.vulkanGPU
	return info
}

type installedRuntimesCache struct {
	mu         sync.Mutex
	gpuBackend string
	expires    time.Time
	current    installedRuntimes
}

func (cache *installedRuntimesCache) detect(ctx context.Context, detector Detector, gpuBackend string) installedRuntimes {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.gpuBackend == gpuBackend && time.Now().Before(cache.expires) {
		return cache.current
	}
	detected := detectInstalledRuntimes(ctx, detector, gpuBackend)
	if ctx.Err() == nil {
		cache.gpuBackend, cache.current, cache.expires = gpuBackend, detected, time.Now().Add(installedRuntimesTTL)
	}
	return detected
}
