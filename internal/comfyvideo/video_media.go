package comfyvideo

import "slices"

var (
	videoNameInputKeys        = []string{"video", "file"}
	controlVideoInputKeys     = []string{"control_video"}
	videoPassThroughInputKeys = []string{"video", "image", "images", "pixels"}
)

func applyVideoReferences(params *Params, graph Graph) {
	uploadedVideos := uploadedVideoNodes(graph)
	controlVideoNodeID, hasControlVideo := firstWiredControlVideo(graph, uploadedVideos)
	for _, nodeID := range sortedNodeIDs(graph) {
		name, isUpload := uploadedVideos[nodeID]
		if !isUpload {
			continue
		}
		if hasControlVideo && nodeID == controlVideoNodeID {
			params.ControlVideo = name
			continue
		}
		params.ReferenceVideos = append(params.ReferenceVideos, name)
	}
}

func firstWiredControlVideo(graph Graph, uploadedVideos map[string]string) (string, bool) {
	for _, nodeID := range sortedNodeIDs(graph) {
		node := graph[nodeID]
		for _, key := range sortedInputKeys(node.Inputs) {
			if !slices.Contains(controlVideoInputKeys, key) {
				continue
			}
			if sourceID, ok := uploadedSource(graph, uploadedVideos, videoPassThroughInputKeys, node.Inputs[key], maxImagePassThroughHops); ok {
				return sourceID, true
			}
		}
	}
	return "", false
}

func uploadedVideoNodes(graph Graph) map[string]string {
	names := map[string]string{}
	for nodeID, node := range graph {
		if !classTypeContains(node, "loadvideo") {
			continue
		}
		for _, key := range videoNameInputKeys {
			if name, ok := literalName(node.Inputs[key]); ok {
				names[nodeID] = name
				break
			}
		}
	}
	return names
}
