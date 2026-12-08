package proxy

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"tensors-router/internal/openai"
	"tensors-router/internal/transportbody"
)

const (
	koboldBackendJobID          = "job_koboldcpp"
	koboldJobAliasPrefix        = "kcpp-"
	koboldJobAliasRandomBytes   = 16
	koboldJobCreatedPrefixLimit = 64 << 10
	sdcppJobsPathPrefix         = "/sdcpp/v1/jobs/"
	koboldJobReplacedMessage    = "KoboldCpp keeps only its latest image job; this job was replaced or has finished"
)

type sdcppBackendJob struct {
	alias   string
	id      string
	created string
}

func (job sdcppBackendJob) aliased() bool {
	return job.alias != ""
}

func (target sdcppJobTarget) issuesKoboldJobAliases() bool {
	return target.backendMode == BackendModeKobold && !target.remote
}

func newKoboldJobAlias() (string, error) {
	random := make([]byte, koboldJobAliasRandomBytes)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return koboldJobAliasPrefix + hex.EncodeToString(random), nil
}

func sdcppJobPath(jobID string) string {
	return sdcppJobsPathPrefix + jobID
}

func (service *Service) aliasKoboldJobSubmission(body []byte, target sdcppJobTarget) []byte {
	job, ok := koboldBackendJobFromSubmission(body)
	if !ok {
		return body
	}
	alias, err := newKoboldJobAlias()
	if err != nil {
		service.logger.Printf("kobold image job alias failed error=%v", err)
		return body
	}
	rewritten, err := transportbody.RewriteJSON(body, transportbody.JSONRewrite{Replacements: map[string]transportbody.StringReplacement{
		"id":       {From: job.id, To: alias},
		"poll_url": {From: sdcppJobPath(job.id), To: sdcppJobPath(alias)},
	}})
	if err != nil {
		return body
	}
	job.alias = alias
	target.backendJob = job
	service.sdcppJobs.remember(alias, target)
	return rewritten
}

func koboldBackendJobFromSubmission(body []byte) (sdcppBackendJob, bool) {
	var submission struct {
		ID      string      `json:"id"`
		Created json.Number `json:"created"`
	}
	if json.Unmarshal(body, &submission) != nil || submission.ID == "" || submission.Created == "" {
		return sdcppBackendJob{}, false
	}
	return sdcppBackendJob{id: submission.ID, created: submission.Created.String()}, true
}

func rejectRawKoboldJobPath(w http.ResponseWriter, path string) bool {
	jobID, ok := sdcppJobIDFromPath(path)
	if !ok || jobID != koboldBackendJobID {
		return false
	}
	writeKoboldJobNotFound(w)
	return true
}

func writeKoboldJobNotFound(w http.ResponseWriter) {
	openai.WriteErrorCode(w, http.StatusNotFound, "invalid_request_error", "job_not_found", koboldJobReplacedMessage)
}
