import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import App from "./App";
import { BrandingProvider } from "@/lib/branding";
import { ConfirmDialogProvider } from "@/components/ConfirmDialog";
import "./i18n";
import "./index.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <BrowserRouter>
      <BrandingProvider>
        <ConfirmDialogProvider>
          <App />
        </ConfirmDialogProvider>
      </BrandingProvider>
    </BrowserRouter>
  </StrictMode>,
);
