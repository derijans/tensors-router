package proxy

type SeparatePoolLane string

const (
	SeparatePoolWholeConfig         SeparatePoolLane = "whole_config"
	SeparatePoolEmbeddingsComponent SeparatePoolLane = "embeddings_component"
)

func separatePoolLaneForReadiness(readiness backendReadiness) SeparatePoolLane {
	if readiness == readinessEmbeddings {
		return SeparatePoolEmbeddingsComponent
	}
	return SeparatePoolWholeConfig
}
