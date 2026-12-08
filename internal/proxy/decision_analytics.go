package proxy

func (service *Service) textRuntimeHoldsDecisionOnlyModel(filename string) bool {
	model, found := service.catalogModelForFilename(filename)
	return found && model.Capabilities.ServesOnlyDecisions(model.HasLLM)
}
