import React, { lazy, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { installDiagnostics } from "./diagnostics.mjs";
import { DiagnosticBoundary } from "./diagnostics.jsx";
import { ClientRoot } from "./remote-hosts";
import { native } from "./api";
import "./style.css";
import { StartupStage, StartupSurface } from "./startup-stage.jsx";
import { restoreInterfaceLanguage } from "./interface-language.mjs";
import { IconHints } from "./icon-hints.jsx";

const Workbench = lazy(() => import("./main.jsx"));

installDiagnostics();
restoreInterfaceLanguage();
// Keep the native menu usable while the workbench is loading or disconnected.
window.cageNativeAction = (command) => {
  if (window.cageWorkbenchAction) return window.cageWorkbenchAction(command);
  if (command === "quit") return native("quitNow");
};
createRoot(document.getElementById("root")).render(
  <DiagnosticBoundary>
    <IconHints />
    <ClientRoot>
      <StartupSurface>
        <Suspense fallback={<StartupStage message="正在打开工作台…" />}>
          <Workbench />
        </Suspense>
      </StartupSurface>
    </ClientRoot>
  </DiagnosticBoundary>,
);

window.addEventListener("hashchange", () => {
  if (location.hash) location.reload();
});
