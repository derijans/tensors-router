package hardware

import (
	"context"
	"slices"
	"strings"
)

const vulkanInfoCommand = "vulkaninfo"

var vulkanGPUDeviceTypes = []string{"DISCRETE_GPU", "INTEGRATED_GPU", "VIRTUAL_GPU"}

func detectVulkanGPU(ctx context.Context, detector Detector) bool {
	output, ok := probeCommandWithin(ctx, slowProbeLimit, detector, vulkanInfoCommand, "--summary")
	return ok && slices.ContainsFunc(vulkanGPUDeviceTypes, func(deviceType string) bool {
		return strings.Contains(string(output), deviceType)
	})
}
