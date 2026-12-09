import { describe, expect, it } from "vitest";
import { clusterPeer, masterCertificateHosts, mergeCertificateHosts, slaveCertificateHosts } from "../features/security/security-host-suggestions-data";
import { hostsField } from "../features/security/security-form-frame-view";
import { SafeHTML } from "../lib/safe-html";
import { wizardSummary } from "./security-wizard-fixtures";

const workerPeer = {node_id: "worker", dial_host: "worker.lan", observed_ip: "10.0.0.7", master_host: "master.lan"};

describe("certificate host suggestions", () => {
  it("merges hosts once, keeping first spelling and order, without wildcards or brackets", () => {
    expect(mergeCertificateHosts(["Worker.LAN", " ", "0.0.0.0"], ["worker.lan", "[2001:db8::1]", "[::]", "::", "2001:DB8::1", "10.0.0.7"]))
      .toEqual(["Worker.LAN", "2001:db8::1", "10.0.0.7"]);
  });

  it("finds the cluster peer the master recorded for a node", () => {
    const master = wizardSummary("master", {cluster_peers: [workerPeer]});
    expect(clusterPeer(master, "worker")).toEqual(workerPeer);
    expect(clusterPeer(master, "other")).toBeUndefined();
    expect(clusterPeer(wizardSummary("old-master"), "worker")).toBeUndefined();
  });

  it("adds the host the master dials and the IP it observed to a slave's own hosts", () => {
    const slave = wizardSummary("worker", {default_hosts: ["127.0.0.1", "10.0.0.7"]});
    expect(slaveCertificateHosts(slave, workerPeer)).toEqual(["127.0.0.1", "10.0.0.7", "worker.lan"]);
    expect(slaveCertificateHosts(slave, undefined)).toEqual(["127.0.0.1", "10.0.0.7"]);
  });

  it("adds the hosts slaves use to reach the master to the master's own hosts", () => {
    const master = wizardSummary("master", {default_hosts: ["127.0.0.1"], cluster_peers: [workerPeer, {node_id: "plain"}]});
    expect(masterCertificateHosts(master, ["https://[2001:db8::5]:8443", "https://master.lan:8443", "not a url"]))
      .toEqual(["127.0.0.1", "master.lan", "2001:db8::5"]);
  });

  it("suggests nothing beyond defaults when no summary is loaded", () => {
    expect(masterCertificateHosts(null, [])).toEqual([]);
    expect(slaveCertificateHosts(null, undefined)).toEqual([]);
  });

  it("prefills the hosts field with suggestions while defaults stay the placeholder", () => {
    const prefilled = SafeHTML.render(hostsField(["10.0.0.7", "<worker>"], ["127.0.0.1"]));
    expect(prefilled).toContain(`placeholder="127.0.0.1">10.0.0.7, &lt;worker&gt;</textarea>`);
    expect(prefilled).toContain("Prefilled with");
    const empty = SafeHTML.render(hostsField([], ["127.0.0.1"]));
    expect(empty).toContain(`placeholder="127.0.0.1"></textarea>`);
    expect(empty).not.toContain("Prefilled with");
  });
});
