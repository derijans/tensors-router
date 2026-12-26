package backendrelease

import (
	"fmt"
	"slices"
	"strings"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/hardware"
)

type Recommendation struct {
	Build       *Build
	Fallback    bool
	SuitsNode   bool
	NeedsChoice bool
	Reason      string
}

func Recommend(backendID string, catalog BuildCatalog, node Node) Recommendation {
	onPlatform := slices.DeleteFunc(slices.Clone(catalog.Builds), func(build Build) bool {
		return build.OS != node.OS || build.Architecture != node.Architecture
	})
	if len(onPlatform) == 0 {
		return Recommendation{Reason: fmt.Sprintf("no official build for this platform (%s)", node.platform())}
	}
	candidates := slices.DeleteFunc(slices.Clone(onPlatform), func(build Build) bool { return build.ManualOnly })
	if len(candidates) == 0 {
		return Recommendation{NeedsChoice: true, Reason: fmt.Sprintf("only special builds exist for %s; choose a build", node.platform())}
	}
	if backendID == backendkind.KoboldCPP {
		return recommendKoboldBuild(candidates, node)
	}
	fit := fitAccelerator(candidates, node)
	if fit.needsChoice {
		return Recommendation{NeedsChoice: true, Reason: fit.reason}
	}
	if len(fit.builds) > 0 {
		return chooseOnly(fit.builds)
	}
	return recommendFallback(candidates, node, fit.reason)
}

func recommendFallback(candidates []Build, node Node, reason string) Recommendation {
	if node.VulkanAvailable {
		if vulkan := buildsFor(candidates, hardware.GPUBackendVulkan); len(vulkan) > 0 {
			return chooseOnly(vulkan).asFallback(reason + "; the Vulkan build still uses the GPU")
		}
	}
	if cpu := buildsFor(candidates, hardware.GPUBackendCPU); len(cpu) > 0 {
		return chooseOnly(cpu).asFallback(reason + "; the CPU build runs without the GPU")
	}
	return Recommendation{Reason: reason}
}

func chooseOnly(builds []Build) Recommendation {
	if len(builds) == 1 {
		return Recommendation{Build: &builds[0], SuitsNode: true}
	}
	names := make([]string, len(builds))
	for index, build := range builds {
		names[index] = build.AssetName
	}
	return Recommendation{NeedsChoice: true, Reason: "several builds fit equally, choose one: " + strings.Join(names, ", ")}
}

func (recommendation Recommendation) asFallback(reason string) Recommendation {
	if recommendation.Build == nil {
		return recommendation
	}
	recommendation.Fallback = true
	recommendation.SuitsNode = false
	recommendation.Reason = reason
	return recommendation
}

func (recommendation Recommendation) leavesGPUUnused() bool {
	return recommendation.Fallback && recommendation.Build.Accelerator == hardware.GPUBackendCPU
}
