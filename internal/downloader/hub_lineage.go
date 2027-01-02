package downloader

import (
	"context"
	"net/url"
)

const quantizedRelation = "quantized"

type hubLineage struct {
	BaseModels struct {
		Relation string `json:"relation"`
		Models   []struct {
			ID string `json:"id"`
		} `json:"models"`
	} `json:"baseModels"`
}

func (client *HubClient) QuantizedFrom(ctx context.Context, repository string, token string) (string, error) {
	if err := ValidateRepository(repository); err != nil {
		return "", err
	}
	owner, name, _ := splitRepository(repository)
	var lineage hubLineage
	if err := client.getJSON(ctx, "/models/"+url.PathEscape(owner)+"/"+url.PathEscape(name)+"?expand=baseModels", token, &lineage); err != nil {
		return "", err
	}
	originals := lineage.BaseModels.Models
	if lineage.BaseModels.Relation != quantizedRelation || len(originals) != 1 || ValidateRepository(originals[0].ID) != nil {
		return "", nil
	}
	return originals[0].ID, nil
}

func (manager *Manager) QuantizedFrom(ctx context.Context, repository string) (string, error) {
	return manager.hub.QuantizedFrom(ctx, repository, manager.token(""))
}
