package vllmconvert

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"tensors-router/internal/cluster"
	"tensors-router/internal/downloader"
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmmodelfiles"
)

type SystemMemory struct {
	TotalMB int64
	FreeMB  int64
}

type ConfigFile struct {
	ID      string
	Content []byte
}

type Deps interface {
	SiteControlAllowed() bool
	ManagedByMaster() bool
	NodeID() string
	RemoteNodeURL(nodeID string) (nodeURL string, known bool)
	ClusterClient() *cluster.Client

	DefaultBackendMode() string
	ReadConfig(id string) (ConfigFile, error)
	TakenNames() ([]string, error)
	CreateConfig(name string, content []byte) error
	RemoteConfigCreated(ctx context.Context, nodeURL string) error

	HashModelFile(path string) (string, error)
	OriginOfModelFile(path string) string
	SystemMemory(ctx context.Context) (SystemMemory, bool)
}

type Options struct {
	DataDir               string
	VLLM                  vllm.Service
	Downloader            downloader.Service
	DownloaderUnavailable string
	PollInterval          time.Duration
	RetryInterval         time.Duration
}

type Component struct {
	deps    Deps
	options Options
	logger  *log.Logger
	waiting *waitingConversions

	creating sync.Mutex

	storeOnce  sync.Once
	store      *vllmmodelfiles.Store
	storeError error
}

var (
	ErrConfigNotFound = errors.New("the config was not found on this node")

	errNoVLLM = errors.New("vLLM is not available on this node")
)

const (
	defaultPollInterval  = 2 * time.Second
	defaultRetryInterval = time.Minute
)

func New(deps Deps, options Options, logger *log.Logger) *Component {
	if options.PollInterval <= 0 {
		options.PollInterval = defaultPollInterval
	}
	if options.RetryInterval <= 0 {
		options.RetryInterval = defaultRetryInterval
	}
	component := &Component{deps: deps, options: options, logger: logger}
	component.waiting = newWaitingConversions(component)
	return component
}

func (component *Component) Start() {
	if component.options.VLLM == nil {
		return
	}
	if err := component.removeDraftsOfLastRun(); err != nil {
		component.logger.Printf("old config and tokenizer uploads could not be removed: %v", err)
	}
	if err := component.waiting.resume(); err != nil {
		component.logger.Printf("waiting vLLM conversions could not be read: %v", err)
	}
}

func (component *Component) Close(ctx context.Context) error {
	err := component.waiting.close(ctx)
	if component.store != nil {
		err = errors.Join(err, component.store.Close())
	}
	return err
}

func (component *Component) modelFiles() (*vllmmodelfiles.Store, error) {
	component.storeOnce.Do(func() {
		component.store, component.storeError = vllmmodelfiles.OpenStore(component.options.DataDir)
	})
	return component.store, component.storeError
}

func (component *Component) removeDraftsOfLastRun() error {
	store, err := component.modelFiles()
	if err != nil {
		return err
	}
	return store.RemoveAllDrafts()
}
