package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tensors-router/internal/atomicfile"
	"tensors-router/internal/cook"
	"tensors-router/internal/downloader"
	"tensors-router/internal/hardware"
	"tensors-router/internal/proxy/vllmconvert"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

const vllmAvailabilityTimeLimit = 2 * time.Second

type vllmConvertDeps struct {
	nodeBackendsDeps
}

func (deps vllmConvertDeps) DefaultBackendMode() string {
	return deps.service.backendMode
}

func (deps vllmConvertDeps) ReadConfig(id string) (vllmconvert.ConfigFile, error) {
	models, err := deps.service.catalog.List()
	if err != nil {
		return vllmconvert.ConfigFile{}, err
	}
	for _, model := range models {
		if model.ID == id {
			content, err := os.ReadFile(model.Path)
			return vllmconvert.ConfigFile{ID: model.ID, Content: content}, err
		}
	}
	return vllmconvert.ConfigFile{}, vllmconvert.ErrConfigNotFound
}

func (deps vllmConvertDeps) TakenNames() ([]string, error) {
	models, err := deps.service.catalog.List()
	if err != nil {
		return nil, err
	}
	var taken []string
	for _, model := range models {
		taken = append(append(taken, model.ID, model.ImageID), model.ServedNames...)
	}
	stored, err := deps.service.storedRecipes()
	if err != nil {
		return nil, err
	}
	for _, recipe := range stored {
		taken = append(taken, recipe.ID, recipe.PublicID, recipe.PublicImageID)
	}
	return taken, nil
}

func (deps vllmConvertDeps) CreateConfig(name string, content []byte) error {
	var options cook.Options
	if err := json.Unmarshal(content, &options); err != nil {
		return err
	}
	if err := validateConfigFile(content, options, deps.service.backendMode); err != nil {
		return err
	}
	target, err := deps.service.localConfigFileTarget(name + configFileExtension)
	if err != nil {
		return err
	}
	if err := refuseNameOnDisk(target); err != nil {
		return err
	}
	if err := atomicfile.Create(target, content, 0o600); err != nil {
		return err
	}
	return deps.service.refreshLocalRegistry()
}

func refuseNameOnDisk(target string) error {
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), filepath.Base(target)) {
			return fmt.Errorf("%s: %w", entry.Name(), fs.ErrExist)
		}
	}
	return nil
}

func (deps vllmConvertDeps) RemoteConfigCreated(ctx context.Context, nodeURL string) error {
	return deps.service.refreshRemoteConfigNode(ctx, nodeURL)
}

func (deps vllmConvertDeps) HashModelFile(path string) (string, error) {
	if index := deps.service.assets.index; index != nil {
		asset, err := index.IndexFile(path)
		return asset.SHA256, err
	}
	digest, _, err := downloader.SHA256File(path)
	return digest, err
}

func (deps vllmConvertDeps) OriginOfModelFile(path string) string {
	if index := deps.service.assets.index; index != nil {
		if digest, known := index.CachedFileHash(path); known {
			if origin, found := index.Origin(digest); found {
				return origin.Repository
			}
		}
	}
	service := deps.service.downloads.Downloader()
	if service == nil {
		return ""
	}
	root := service.Capability().StorageRoot
	inside, err := filepath.Rel(root, path)
	if root == "" || err != nil || !filepath.IsLocal(inside) {
		return ""
	}
	owner, name := filepath.Dir(filepath.Dir(inside)), filepath.Base(filepath.Dir(inside))
	repository := owner + "/" + name
	if downloader.ValidateRepository(repository) != nil {
		return ""
	}
	return repository
}

func (deps vllmConvertDeps) SystemMemory(ctx context.Context) (vllmconvert.SystemMemory, bool) {
	view := deps.service.nodeMemoryView(ctx)
	switch {
	case view == nil:
		return vllmconvert.SystemMemory{}, false
	case view.SystemRAM != nil:
		return vllmconvert.SystemMemory{TotalMB: view.SystemRAM.TotalMB, FreeMB: view.SystemRAM.TotalMB - view.SystemRAM.UsedMB}, true
	case view.Kind == hardware.MemoryKindRAM:
		return vllmconvert.SystemMemory{TotalMB: view.TotalMB, FreeMB: view.TotalMB - view.UsedMB}, true
	default:
		return vllmconvert.SystemMemory{}, false
	}
}

func (service *Service) ResumeVLLMConversions() {
	service.vllmConvert.Start()
}

func (service *Service) vllmAvailability(ctx context.Context) *siteapi.NodeVLLM {
	if service.vllm == nil {
		return &siteapi.NodeVLLM{}
	}
	ctx, cancel := context.WithTimeout(ctx, vllmAvailabilityTimeLimit)
	defer cancel()
	return &siteapi.NodeVLLM{Ready: service.vllm.State(ctx).LifecycleState == vllm.LifecycleReady}
}
