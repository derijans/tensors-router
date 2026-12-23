package proxy

import (
	"context"
	"errors"
	"net/http"
	"time"
)

var errHelperNodeUnreachable = errors.New("helper node is not reachable")

func (service *Service) relayToHelper(ctx context.Context, path string, request *http.Request, body []byte, lease offloadLease) (*http.Response, error) {
	nodeURL := service.registry.NodeURLsByID()[lease.HelperNodeID]
	if nodeURL == "" {
		service.recordRelayRefusal(lease, relayRefusedHelperUnreachable, errHelperNodeUnreachable.Error())
		return nil, errHelperNodeUnreachable
	}
	watched, lentRequest := service.scheduler.relayStall.Begin(ctx, lease.HelperNodeID)
	response, err := service.forwardBorrowedRequest(watched, nodeURL, path, request, body, lease)
	if err != nil {
		service.recordRelayRefusal(lease, relayRefusalReason(watched), err.Error())
		lentRequest.End()
		return nil, err
	}
	lentRequest.Answered()
	return responseWithRelease(response, lentRequest.End), nil
}

func (service *Service) relayMastersOwnRequest(ctx context.Context, lane string, ownerModelID string, r *http.Request, body []byte) (*http.Response, error) {
	lease, live := service.scheduler.leaseBook.IssuedLease(lane, service.nodeID, ownerModelID, time.Now())
	if !live {
		service.recordRelayRefusal(offloadLease{Lane: lane, OwnerNodeID: service.nodeID, OwnerModelID: ownerModelID}, relayRefusedNoLiveLease, noLiveLeaseDetail)
		return nil, errOffloadReturned
	}
	relayed, relayedBody := requestAddressedToHelper(r, body, lease)
	return service.relayToHelper(ctx, r.URL.Path, relayed, relayedBody, lease)
}

func answerUnlessReturned(response *http.Response, err error) (*http.Response, error) {
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusConflict {
		_ = response.Body.Close()
		return nil, errOffloadReturned
	}
	return response, nil
}
