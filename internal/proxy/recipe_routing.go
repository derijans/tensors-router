package proxy

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	routeranalytics "tensors-router/internal/analytics"
	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
	"tensors-router/internal/recipes"
)

func (service *Service) handleRecipeModelRequest(w http.ResponseWriter, r *http.Request, body []byte, publicID string) bool {
	recipe, component, ok := service.recipeModelComponent(publicID, r.URL.Path)
	if !ok {
		return false
	}
	if !service.recipeComponentEnabled(component) {
		openai.WriteError(w, http.StatusNotFound, "not_found", fmt.Sprintf("recipe %q uses a disabled model", publicID))
		return true
	}
	route := routeFromRecipeComponent(recipe, component, false, cluster.RouteLaneText)
	profile := service.localChatTemplateProfile(component.ConfigFilename, component.NodeID != service.nodeID)
	readiness := modelReadiness(r.URL.Path)
	requestBody, transformErr := transformBufferedTransportRequestBody(r, body, component.ModelID, readiness, profile, true, false)
	if transformErr != nil {
		writeTransportError(w, transformErr)
		return true
	}
	usageInjected := false
	var response *http.Response
	var err error
	var analyticsEvent routeranalytics.Event
	var workFinalizer routeranalytics.EventFinalizer
	recordAnalytics := false
	if component.NodeID != service.nodeID {
		route.Remote = true
		response, err = service.forwardRemote(r.Context(), r, requestBody, route)
	} else {
		backendMode, modeErr := service.recipeComponentBackendMode(component)
		if modeErr != nil {
			openai.WriteError(w, http.StatusBadRequest, "invalid_request_error", modeErr.Error())
			return true
		}
		if backendMode == BackendModeVLLM && !vllmInferenceAllowed(r.Method, r.URL.Path) {
			openai.WriteEndpointNotFound(w)
			return true
		}
		requestBody, usageInjected = injectStreamUsageOption(requestBody, r.URL.Path, backendMode)
		started := time.Now()
		analyticsEvent = service.analytics.newEvent(started, r, requestBody, component.ModelID, textAnalyticsSection(r.URL.Path), backendMode)
		analyticsEvent.PromptBytes = int64(len(body))
		recordAnalytics = true
		response, workFinalizer, err = service.forwardWithFallbackObserved(r.Context(), r, requestBody, backendForwardTarget{modelID: component.ModelID, configFilename: component.ConfigFilename, hasModel: true, readiness: readiness, mode: backendMode})
	}
	if err != nil {
		if recordAnalytics {
			service.analytics.recordForwardFailure(r.Context(), analyticsEvent, err, workFinalizer)
		}
		service.writeBackendFailure(w, err)
		return true
	}
	if r.URL.Path == "/v1/responses" {
		backendMode, modeErr := service.recipeComponentBackendMode(component)
		if modeErr == nil && backendMode == BackendModeVLLM {
			response = service.responseWithVLLMTracking(response, vllmResponseTarget{
				publicID:       publicID,
				localID:        component.ModelID,
				configFilename: component.ConfigFilename,
				remote:         route.Remote,
				nodeURL:        route.NodeURL,
			})
		}
	}
	if recordAnalytics {
		response = service.analytics.withResponse(response, analyticsEvent, workFinalizer)
	}
	response = clientStreamUsage(response, usageInjected)
	if err := service.writeModelProxyResponse(w, response, publicID, true); err != nil {
		return true
	}
	return true
}

func (service *Service) handleRecipeImageRequest(w http.ResponseWriter, r *http.Request, body []byte, publicImageID string) bool {
	recipe, component, ok := service.recipeImageComponent(publicImageID)
	if !ok {
		return false
	}
	if !service.recipeComponentEnabled(component) {
		openai.WriteError(w, http.StatusNotFound, "not_found", fmt.Sprintf("recipe %q uses a disabled model", publicImageID))
		return true
	}
	route := routeFromRecipeComponent(recipe, component, false, cluster.RouteLaneImage)
	request := rewriteImageRequest(r, publicImageID, component.ImageID)
	requestBody := rewriteImageRequestBody(body, publicImageID, component.ImageID, r)
	var response *http.Response
	var err error
	var analyticsEvent routeranalytics.Event
	var workFinalizer routeranalytics.EventFinalizer
	recordAnalytics := false
	jobBackendMode := ""
	if component.NodeID != service.nodeID {
		route.Remote = true
		response, err = service.forwardRemote(r.Context(), request, requestBody, route)
	} else {
		backendMode, modeErr := service.recipeComponentBackendMode(component)
		if modeErr != nil {
			openai.WriteError(w, http.StatusBadRequest, "invalid_request_error", modeErr.Error())
			return true
		}
		if backendMode == BackendModeVLLM && !vllmInferenceAllowed(r.Method, r.URL.Path) {
			openai.WriteEndpointNotFound(w)
			return true
		}
		jobBackendMode = backendMode
		if backendMode == BackendModeLlamaSDCPP && component.ModelID != "" {
			if err := service.loadLocalRuntimeForRequest(r.Context(), backendMode, component.ModelID, component.ConfigFilename, readinessText); err != nil {
				service.writeClientError(w, http.StatusBadGateway, "backend_error", err)
				return true
			}
		}
		started := time.Now()
		analyticsEvent = service.analytics.newEvent(started, request, requestBody, component.ImageID, routeranalytics.SectionImage, backendMode)
		recordAnalytics = true
		response, workFinalizer, err = service.forwardWithFallbackObserved(r.Context(), request, requestBody, backendForwardTarget{modelID: component.ImageID, configFilename: component.ConfigFilename, hasModel: true, readiness: readinessImage, mode: backendMode})
	}
	if err != nil {
		if recordAnalytics {
			service.analytics.recordForwardFailure(r.Context(), analyticsEvent, err, workFinalizer)
		}
		service.writeClientError(w, http.StatusBadGateway, "backend_error", err)
		return true
	}
	if isSdcppJobSubmissionPath(r.URL.Path) {
		response = service.responseWithSdcppJobTracking(response, sdcppJobTarget{
			publicImageID:  publicImageID,
			configFilename: component.ConfigFilename,
			backendMode:    jobBackendMode,
			remote:         route.Remote,
			nodeURL:        route.NodeURL,
		})
	}
	if recordAnalytics {
		response = service.analytics.withResponse(response, analyticsEvent, workFinalizer)
	}
	if err := service.writeProxyResponse(w, response, publicImageID, true); err != nil {
		return true
	}
	return true
}

func (service *Service) loadRecipe(ctx context.Context, publicID string) (bool, error) {
	if service.recipeStore == nil {
		return false, nil
	}
	recipe, text, hasText := service.recipeStore.Text(publicID)
	_, embeddings, hasEmbeddings := service.recipeStore.Embeddings(publicID)
	_, image, hasImage := service.recipeStore.Image(recipe.PublicImageID)
	_, voice, hasVoice := service.recipeStore.Voice(publicID)
	_, music, hasMusic := service.recipeStore.Music(publicID)
	if !hasText && !hasEmbeddings && !hasImage && !hasVoice && !hasMusic {
		return false, nil
	}
	if hasText {
		if err := service.loadRecipeComponent(ctx, recipe, text, readinessText); err != nil {
			return true, err
		}
	}
	if hasEmbeddings && !sameRecipeComponent(text, embeddings) {
		if err := service.loadRecipeComponent(ctx, recipe, embeddings, readinessText); err != nil {
			return true, err
		}
	}
	if hasImage {
		if err := service.loadRecipeComponent(ctx, recipe, image, readinessImage); err != nil {
			return true, err
		}
	}
	if hasVoice && !sameRecipeComponent(text, voice) && !sameRecipeComponent(embeddings, voice) {
		if err := service.loadRecipeComponent(ctx, recipe, voice, readinessSpeech); err != nil {
			return true, err
		}
	}
	if hasMusic && !sameRecipeComponent(text, music) && !sameRecipeComponent(embeddings, music) && !sameRecipeComponent(voice, music) {
		if err := service.loadRecipeComponent(ctx, recipe, music, readinessMusic); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (service *Service) loadRecipeComponent(ctx context.Context, recipe recipes.Recipe, component recipes.Component, readiness backendReadiness) error {
	if !service.recipeComponentEnabled(component) {
		return fmt.Errorf("recipe %q uses disabled config %q", recipe.ID, component.ConfigFilename)
	}
	modelID := component.ModelID
	if readiness == readinessImage {
		modelID = component.ImageID
	}
	route := routeFromRecipeComponent(recipe, component, component.NodeID != service.nodeID, routeLaneForReadiness(readiness))
	if route.Remote {
		ctx, cancel := contextForRemoteModelLoad(ctx, service.registry.ConfigBackendMode(component.NodeID, component.ConfigFilename))
		defer cancel()
		return service.clusterClient.Load(ctx, route.NodeURL, modelID)
	}
	backendMode, err := service.recipeComponentBackendMode(component)
	if err != nil {
		return err
	}
	if component.Kind == recipes.KindVoice {
		if model, ok, modelErr := service.recipeComponentModel(component); modelErr != nil {
			return modelErr
		} else if ok {
			readiness = readinessForVoiceModel(model, backendMode)
		} else if backendMode != BackendModeKobold {
			readiness = readinessText
		}
	}
	return service.loadLocalConfig(ctx, backendMode, modelID, component.ConfigFilename, readiness)
}

func (service *Service) recipeModelComponent(publicID string, path string) (recipes.Recipe, recipes.Component, bool) {
	if service.recipeStore == nil {
		return recipes.Recipe{}, recipes.Component{}, false
	}
	if isEmbeddingsPath(path) {
		if recipe, component, ok := service.recipeStore.Embeddings(publicID); ok {
			return recipe, component, true
		}
	}
	recipe, component, ok := service.recipeStore.Text(publicID)
	return recipe, component, ok
}

func (service *Service) recipeImageComponent(publicImageID string) (recipes.Recipe, recipes.Component, bool) {
	if service.recipeStore == nil {
		return recipes.Recipe{}, recipes.Component{}, false
	}
	return service.recipeStore.Image(publicImageID)
}

func (service *Service) recipeAudioComponent(publicID string, lane string) (recipes.Recipe, recipes.Component, bool) {
	if service.recipeStore == nil {
		return recipes.Recipe{}, recipes.Component{}, false
	}
	if lane == recipes.KindMusic {
		return service.recipeStore.Music(publicID)
	}
	return service.recipeStore.Voice(publicID)
}

func routeFromRecipeComponent(recipe recipes.Recipe, component recipes.Component, remote bool, lane string) cluster.Route {
	return cluster.Route{
		PublicID:      recipe.PublicID,
		LocalID:       component.ModelID,
		PublicImageID: recipe.PublicImageID,
		LocalImageID:  component.ImageID,
		Filename:      component.ConfigFilename,
		NodeID:        component.NodeID,
		NodeURL:       component.NodeURL,
		Remote:        remote,
		Lane:          lane,
	}
}

func (service *Service) recipeComponentBackendMode(component recipes.Component) (string, error) {
	models, err := service.catalog.List()
	if err != nil {
		return "", err
	}
	modelID := component.ModelID
	if component.Kind == recipes.KindImage && strings.TrimSpace(component.ImageID) != "" {
		modelID = component.ImageID
	}
	for _, model := range models {
		if model.Filename != component.ConfigFilename {
			continue
		}
		if model.ID == modelID || model.ImageID == modelID || strings.TrimSpace(modelID) == "" {
			return service.catalogModelBackendMode(model)
		}
	}
	return service.resolveBackendMode("")
}

func (service *Service) recipeComponentModel(component recipes.Component) (catalog.Model, bool, error) {
	models, err := service.catalog.List()
	if err != nil {
		return catalog.Model{}, false, err
	}
	modelID := component.ModelID
	if component.Kind == recipes.KindImage && strings.TrimSpace(component.ImageID) != "" {
		modelID = component.ImageID
	}
	for _, model := range models {
		if model.Filename != component.ConfigFilename {
			continue
		}
		if model.ID == modelID || model.ImageID == modelID || strings.TrimSpace(modelID) == "" {
			return model, true, nil
		}
	}
	return catalog.Model{}, false, nil
}

func (service *Service) recipeComponentEnabled(component recipes.Component) bool {
	if service.registry != nil {
		return !service.registry.ConfigDisabled(component.NodeID, component.ConfigFilename)
	}
	if component.NodeID != "" && component.NodeID != service.nodeID {
		return false
	}
	model, ok, err := service.recipeComponentModel(component)
	if err != nil || !ok {
		return false
	}
	enabled, err := service.localModelEnabled(context.Background(), model.ID)
	return err == nil && enabled
}

func audioClusterLane(lane string) string {
	if lane == recipes.KindMusic {
		return cluster.RouteLaneMusic
	}
	return cluster.RouteLaneVoice
}

func sameRecipeComponent(left recipes.Component, right recipes.Component) bool {
	return left.NodeID == right.NodeID && left.ConfigFilename == right.ConfigFilename && left.ModelID == right.ModelID
}

func (service *Service) handleRecipeAudioRequest(w http.ResponseWriter, r *http.Request, body []byte, publicID string, lane string) bool {
	recipe, component, ok := service.recipeAudioComponent(publicID, lane)
	if !ok {
		return false
	}
	if !service.recipeComponentEnabled(component) {
		openai.WriteError(w, http.StatusNotFound, "not_found", fmt.Sprintf("recipe %q uses a disabled model", publicID))
		return true
	}
	route := routeFromRecipeComponent(recipe, component, false, audioClusterLane(lane))
	requestBody := body
	if requestBodyLooksJSON(body, r) {
		requestBody = rewriteRequestModel(body, component.ModelID)
	}
	forwarded, ok := service.forwardRecipeAudio(w, r, requestBody, route, component, lane)
	if ok {
		_ = service.writeProxyResponse(w, forwarded.tracking.wrap(forwarded.response), publicID, false)
	}
	return true
}

func (service *Service) forwardRecipeAudio(w http.ResponseWriter, r *http.Request, requestBody []byte, route cluster.Route, component recipes.Component, lane string) (registryForward, bool) {
	var forwarded registryForward
	var err error
	if component.NodeID != service.nodeID {
		route.Remote = true
		forwarded.response, err = service.forwardRemote(r.Context(), r, requestBody, route)
	} else {
		backendMode, admitted := service.admitLocalRecipeAudio(w, r, component, lane)
		if !admitted {
			return forwarded, false
		}
		forwarded.tracking = forwardAnalytics{analytics: service.analytics}
		forwarded.tracking.event = service.analytics.newEvent(time.Now(), r, requestBody, component.ModelID, audioAnalyticsSection(lane), backendMode)
		target := backendForwardTarget{modelID: component.ModelID, configFilename: component.ConfigFilename, hasModel: true, readiness: audioReadiness(r.URL.Path, lane, backendMode), mode: backendMode}
		forwarded.response, forwarded.tracking.finalizer, err = service.forwardWithFallbackObserved(r.Context(), r, requestBody, target)
	}
	if err != nil {
		forwarded.tracking.recordFailure(r.Context(), err)
		service.writeClientError(w, http.StatusBadGateway, "backend_error", err)
		return forwarded, false
	}
	return forwarded, true
}

func (service *Service) admitLocalRecipeAudio(w http.ResponseWriter, r *http.Request, component recipes.Component, lane string) (string, bool) {
	backendMode, err := service.recipeComponentBackendMode(component)
	if err != nil {
		openai.WriteError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return "", false
	}
	if backendMode == BackendModeVLLM && !vllmInferenceAllowed(r.Method, r.URL.Path) {
		openai.WriteEndpointNotFound(w)
		return "", false
	}
	if backendMode != BackendModeLlamaSDCPP {
		return backendMode, true
	}
	model, ok, err := service.recipeComponentModel(component)
	if err != nil {
		service.writeClientError(w, http.StatusInternalServerError, "catalog_error", err)
		return "", false
	}
	if !ok || lane == recipes.KindMusic || !modelSupportsLlamaAudioPath(model, r.URL.Path) {
		openai.WriteError(w, http.StatusNotImplemented, "unsupported_backend", "audio route is not supported by the selected split backend config")
		return "", false
	}
	return backendMode, true
}
