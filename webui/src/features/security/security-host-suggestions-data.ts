import type { SecurityClusterPeer, SecuritySummary } from "../../types";
import { isWildcardHost, urlHost } from "../security-wizard/wizard-address-data";

export function mergeCertificateHosts(...groups: readonly (readonly string[])[]): string[] {
  const seen = new Set<string>();
  const merged: string[] = [];
  for (const host of groups.flat().map(unbracketedHost)) {
    const key = host.toLowerCase();
    if (isWildcardHost(host) || seen.has(key)) {
      continue;
    }
    seen.add(key);
    merged.push(host);
  }
  return merged;
}

export function clusterPeer(masterSummary: SecuritySummary | null | undefined, nodeID: string): SecurityClusterPeer | undefined {
  return masterSummary?.cluster_peers?.find(peer => peer.node_id === nodeID);
}

export function slaveCertificateHosts(slaveSummary: SecuritySummary | null | undefined, peer: SecurityClusterPeer | undefined): string[] {
  return mergeCertificateHosts(slaveSummary?.default_hosts ?? [], [peer?.dial_host ?? "", peer?.observed_ip ?? ""]);
}

export function masterCertificateHosts(masterSummary: SecuritySummary | null | undefined, slaveMasterURLs: readonly string[]): string[] {
  const peerMasterHosts = (masterSummary?.cluster_peers ?? []).map(peer => peer.master_host ?? "");
  return mergeCertificateHosts(masterSummary?.default_hosts ?? [], peerMasterHosts, slaveMasterURLs.map(urlHost));
}

function unbracketedHost(host: string): string {
  return host.trim().replace(/^\[(.*)\]$/, "$1");
}
