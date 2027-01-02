package siteapi

import (
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmconversion"
	"tensors-router/internal/vllmmodelfiles"
)

type VLLMConversionRequest struct {
	NodeID            string   `json:"node_id"`
	Config            string   `json:"config"`
	ConfigSHA256      string   `json:"config_sha256,omitempty"`
	DraftID           string   `json:"draft_id,omitempty"`
	Repository        string   `json:"repository,omitempty"`
	Revision          string   `json:"revision,omitempty"`
	Token             string   `json:"token,omitempty"`
	Name              string   `json:"name,omitempty"`
	ConfirmedLosses   []string `json:"confirmed_losses,omitempty"`
	AllowIncompatible bool     `json:"allow_incompatible,omitempty"`
	ConfirmUnsafe     bool     `json:"confirm_unsafe,omitempty"`
	MemoryShare       float64  `json:"memory_share,omitempty"`
	SearchByFileName  bool     `json:"search_by_file_name,omitempty"`
	WaitingID         string   `json:"waiting_id,omitempty"`
}

type VLLMConversionPreview struct {
	NodeID       string                   `json:"node_id"`
	Config       string                   `json:"config"`
	ConfigSHA256 string                   `json:"config_sha256"`
	BackendMode  string                   `json:"backend_mode"`
	Name         string                   `json:"name"`
	Model        VLLMConversionModelFile  `json:"model"`
	Files        []vllmmodelfiles.File    `json:"files"`
	Download     *VLLMConversionDownload  `json:"download,omitempty"`
	Downloader   VLLMConversionDownloader `json:"downloader"`
	Originals    []string                 `json:"originals"`
	Report       vllmconversion.Report    `json:"report"`
	Incompatible []vllmconversion.Problem `json:"incompatible"`
	Blockers     []vllmconversion.Problem `json:"blockers"`
	Warnings     []string                 `json:"warnings"`
	Guide        vllm.FormatGuide         `json:"guide"`
	MemoryShare  float64                  `json:"memory_share,omitempty"`
}

type VLLMConversionModelFile struct {
	Path         string                   `json:"path"`
	SizeBytes    int64                    `json:"size_bytes,omitempty"`
	Architecture string                   `json:"architecture,omitempty"`
	Usable       bool                     `json:"usable"`
	Problems     []vllmconversion.Problem `json:"problems"`
}

type VLLMConversionDownload struct {
	Repository     string `json:"repository"`
	Commit         string `json:"commit"`
	Format         string `json:"format"`
	TotalBytes     int64  `json:"total_bytes"`
	WeightBytes    int64  `json:"weight_bytes"`
	DuplicateBytes int64  `json:"duplicate_bytes,omitempty"`
	FreeBytes      int64  `json:"free_bytes"`
	ReservedBytes  int64  `json:"reserved_bytes,omitempty"`
	MarkedUnsafe   bool   `json:"marked_unsafe,omitempty"`
}

type VLLMConversionDownloader struct {
	Available       bool   `json:"available"`
	Reason          string `json:"reason,omitempty"`
	TokenConfigured bool   `json:"token_configured"`
}

type VLLMConversionDraft struct {
	ID    string                `json:"id"`
	Files []vllmmodelfiles.File `json:"files"`
}

type VLLMConversionResult struct {
	NodeID  string                 `json:"node_id"`
	Name    string                 `json:"name"`
	Written bool                   `json:"written"`
	Waiting *VLLMWaitingConversion `json:"waiting,omitempty"`
}

const (
	WaitingStarting    = "starting"
	WaitingDownloading = "downloading"
	WaitingPaused      = "paused"
	WaitingFailed      = "failed"
	WaitingDone        = "done"
)

type VLLMWaitingConversion struct {
	ID             string `json:"id"`
	NodeID         string `json:"node_id"`
	Name           string `json:"name"`
	Source         string `json:"source"`
	Repository     string `json:"repository"`
	Commit         string `json:"commit"`
	JobID          string `json:"job_id,omitempty"`
	State          string `json:"state"`
	CompletedBytes int64  `json:"completed_bytes"`
	TotalBytes     int64  `json:"total_bytes"`
	Error          string `json:"error,omitempty"`
}

type VLLMWaitingConversions struct {
	Conversions []VLLMWaitingConversion `json:"conversions"`
}
