package backendrelease

type UpdateOffer struct {
	Release     Release
	Build       Build
	Files       []Asset
	Signed      bool
	Fallback    bool
	SuitsNode   bool
	NeedsChoice bool
	Reason      string
}

func (offer UpdateOffer) Installable() bool {
	return len(offer.Files) > 0
}

func newestOffer(backendID string, node Node, releases []Release) UpdateOffer {
	best := UpdateOffer{Reason: "no release with files was found"}
	for index, release := range releases {
		offer := offerOf(backendID, node, release)
		if offer.SuitsNode {
			return offer
		}
		if index == 0 || !best.isUseful() && offer.isUseful() {
			best = offer
		}
	}
	return best
}

func (offer UpdateOffer) isUseful() bool {
	return offer.Installable() || offer.NeedsChoice
}

func offerOf(backendID string, node Node, release Release) UpdateOffer {
	recommendation := Recommend(backendID, DescribeAssets(backendID, assetNames(release.Assets)), node)
	offer := UpdateOffer{Release: release, NeedsChoice: recommendation.NeedsChoice, Reason: recommendation.Reason}
	if recommendation.Build == nil {
		return offer
	}
	files := payloadsOf(*recommendation.Build, release.Assets)
	if problem := installationProblem(*recommendation.Build, files); problem != "" {
		offer.Reason = problem
		return offer
	}
	offer.Build, offer.Files = *recommendation.Build, files
	offer.Fallback, offer.SuitsNode = recommendation.Fallback, recommendation.SuitsNode
	return offer
}
