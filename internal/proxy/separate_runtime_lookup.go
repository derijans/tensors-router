package proxy

func (service *Service) separatePoolRuntimesServing(readiness backendReadiness) []*backendRuntime {
	if service.separatePool == nil {
		return nil
	}
	lane := separatePoolLaneForReadiness(readiness)
	var runtimes []*backendRuntime
	for _, entry := range service.separatePool.snapshot() {
		if entry.lane == lane {
			runtimes = append(runtimes, entry.runtime)
		}
	}
	return runtimes
}
