// Test the optional vault components independently of the simple desktop sidebar.
import React, { useState } from "react";
import { createRoot } from "react-dom/client";
import { BrowserVaultBar, PasswordVaultSettings, usePasswordVault } from "../src/password-vault.jsx";

const tab = { id: "web-vault", url: "https://mail.example.test/login" };
const ignore = () => {};
function VaultFixture() {
  const [settings, setSettings] = useState(true);
  const [confirmation, setConfirmation] = useState(null);
  const vault = usePasswordVault(!settings, tab.id);
  if (!settings) return <div className="browser-chrome">
    <BrowserVaultBar ready menu tab={tab} vault={vault} onManage={() => setSettings(true)} />
  </div>;
  return <>
    <button onClick={() => setSettings(false)}>返回工作台</button>
    <PasswordVaultSettings onDirty={ignore} onConfirm={({ confirm }) =>
      new Promise(resolve => setConfirmation({ confirm, resolve }))} />
    {confirmation && <button onClick={() => {
      setConfirmation(null);
      confirmation.resolve(true);
    }}>{confirmation.confirm}</button>}
  </>;
}

export function mountVaultFixture() {
  const desktop = document.getElementById("root");
  desktop.style.display = "none";
  const container = document.createElement("main");
  container.style.cssText = "height:100vh;overflow:auto;padding:16px";
  document.body.append(container);
  const root = createRoot(container);
  root.render(<VaultFixture />);
  window.addEventListener("cage-account-locked", () => {
    root.unmount();
    container.remove();
    desktop.style.display = "";
  }, { once: true });
}
