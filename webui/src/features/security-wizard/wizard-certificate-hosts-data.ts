import { clusterPeer, masterCertificateHosts, slaveCertificateHosts } from "../security/security-host-suggestions-data";
import { type WizardNodeReport, masterReport, slaveReports } from "./wizard-nodes-data";

export function wizardCertificateHosts(report: WizardNodeReport, reports: readonly WizardNodeReport[]): string[] {
  if (report.node.role === "master") {
    const slaveMasterURLs = slaveReports(reports).map(slave => slave.summary?.cluster.master_url ?? "");
    return masterCertificateHosts(report.summary, slaveMasterURLs);
  }
  return slaveCertificateHosts(report.summary, clusterPeer(masterReport(reports)?.summary, report.node.key));
}
