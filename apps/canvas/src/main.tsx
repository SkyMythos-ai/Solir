import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { SolirWorkspace, StaveProvider } from "@solir/ui-react";
import { bootstrapCanvasGraph } from "./bootstrap/createCanvasGraph";
import "./index.css";

const { graph, registry } = bootstrapCanvasGraph();

const rootEl = document.getElementById("root");
if (rootEl) {
  createRoot(rootEl).render(
    <StrictMode>
      <StaveProvider graph={graph} registry={registry}>
        <SolirWorkspace />
      </StaveProvider>
    </StrictMode>
  );
}
