import React from "react";
import { Network, Server } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { TailscalePanel } from "./tailscale";

export function ConnectionTools({ ssh, ...tailscaleProps }) {
  if (!ssh) return <TailscalePanel {...tailscaleProps} />;

  const hosts = Boolean(ssh.page);
  const switchTab = event => {
    const keys = { ArrowLeft: !hosts, ArrowRight: !hosts, Home: false, End: true };
    const next = keys[event.key];
    if (typeof next !== "boolean") return;
    event.preventDefault();
    if (ssh.busy || next === hosts) return;
    const tab = event.currentTarget.querySelector(next ? "#ssh-tab" : "#tailscale-tab");
    tab.focus();
    tab.click();
  };

  return <>
    <div className="connection-tabs" role="tablist" aria-label={tr("连接工具")} onKeyDown={switchTab}>
      <button role="tab" id="tailscale-tab" aria-controls="tailscale-pane" aria-selected={!hosts}
        tabIndex={hosts ? -1 : 0} disabled={hosts && ssh.busy} onClick={() => hosts && ssh.close()}>
        <Network size={17} />{tr("Tailscale 私网")}
      </button>
      <button role="tab" id="ssh-tab" aria-controls="ssh-pane" aria-selected={hosts}
        tabIndex={hosts ? 0 : -1} disabled={!hosts && ssh.busy} onClick={() => !hosts && ssh.openPage()}>
        <Server size={17} />{tr("SSH 主机")}
      </button>
    </div>
    <div className="connection-pane" role="tabpanel" id="tailscale-pane" aria-labelledby="tailscale-tab" hidden={hosts}>
      <TailscalePanel {...tailscaleProps} active={!hosts} />
    </div>
    <div className="connection-pane" role="tabpanel" id="ssh-pane" aria-labelledby="ssh-tab" hidden={!hosts}>
      {ssh.page}
    </div>
  </>;
}
