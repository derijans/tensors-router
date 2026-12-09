import { describe, expect, it } from "vitest";
import { wizardCertificateHosts } from "../features/security-wizard/wizard-certificate-hosts-data";
import { wizardCluster, wizardReport, wizardSummary } from "./security-wizard-fixtures";

describe("wizard certificate hosts", () => {
  const master = wizardReport("master", "master", wizardSummary("master", {
    default_hosts: ["127.0.0.1"],
    cluster_peers: [{node_id: "worker", dial_host: "worker.lan", observed_ip: "10.0.0.7", master_host: "master.lan"}]
  }));
  const worker = wizardReport("worker", "slave", wizardSummary("worker", {
    default_hosts: ["127.0.0.1"],
    cluster: wizardCluster({master_url: "https://192.168.1.10:8443"})
  }));
  const unreachable = wizardReport("gone", "slave", null, "unreachable");
  const reports = [master, worker, unreachable];

  it("covers the hosts every slave uses to reach the master", () => {
    expect(wizardCertificateHosts(master, reports)).toEqual(["127.0.0.1", "master.lan", "192.168.1.10"]);
  });

  it("covers the host and IP the master reaches a slave on", () => {
    expect(wizardCertificateHosts(worker, reports)).toEqual(["127.0.0.1", "worker.lan", "10.0.0.7"]);
  });

  it("falls back to the slave's own hosts when the master recorded no peer", () => {
    expect(wizardCertificateHosts(worker, [worker])).toEqual(["127.0.0.1"]);
  });
});
