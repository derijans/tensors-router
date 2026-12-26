package backendruntimes

import (
	"context"
	"log"
	"time"

	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	"tensors-router/internal/transportbody"
)

type Config struct {
	Management     *backendmanagement.Manager
	Settings       *backendsettings.Manager
	ReadConfigFile func() (config.Config, error)
}

type Component struct {
	deps           Deps
	management     *backendmanagement.Manager
	settings       *backendsettings.Manager
	readConfigFile func() (config.Config, error)
	uploads        uploadLimits
	logger         *log.Logger
	untilDrain     context.Context
	stopUploads    context.CancelFunc
}

type uploadLimits struct {
	largestBytes int64
	longestPause time.Duration
}

func New(deps Deps, config Config, largestStreamedRequest int64, logger *log.Logger) *Component {
	untilDrain, stopUploads := context.WithCancel(context.Background())
	return &Component{
		deps:           deps,
		management:     config.Management,
		settings:       config.Settings,
		readConfigFile: config.ReadConfigFile,
		uploads: uploadLimits{
			largestBytes: min(largestStreamedRequest, backendmanagement.MaximumPayloadBytes),
			longestPause: transportbody.LongestUploadPause,
		},
		logger:      logger,
		untilDrain:  untilDrain,
		stopUploads: stopUploads,
	}
}

func (component *Component) StopUploads() {
	component.stopUploads()
}

func (component *Component) available() bool {
	return component.management != nil && component.settings != nil
}
