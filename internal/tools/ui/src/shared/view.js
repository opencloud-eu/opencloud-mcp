// what every view shares: the connection to the host, the tool result it sends, OpenCloud's colors
// in the host's light or dark, and the host's font, as a view brings none
import { applyHostFonts, useApp } from "@modelcontextprotocol/ext-apps/react";
import { useEffect, useState } from "react";

const root = document.documentElement;

const theme = (ctx) => {
  const scheme = ctx?.theme === "dark" ? "dark" : "light";
  for (const [role, color] of Object.entries(OPENCLOUD_ROLES[scheme])) {
    root.style.setProperty(`--oc-role-${role.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`, color);
  }
  // the dark variant goes by the data attribute, not color-scheme: a frame whose color-scheme
  // differs from its host's (LibreChat leaves it normal) gets an opaque canvas behind the corners
  root.dataset.colorScheme = scheme;

  if (ctx?.styles?.css?.fonts) {
    applyHostFonts(ctx.styles.css.fonts);
  }
  // only the font of the host's variables: its colors would take the names of Tailwind's
  const font = ctx?.styles?.variables?.["--font-sans"];
  if (font) {
    root.style.setProperty("--font-sans", font);
  }
};

// the colors are there before the first render
theme();

// useView connects the view name to its host: result is the tool's structuredContent once it
// comes, error what went wrong instead
export const useView = (name) => {
  const [result, setResult] = useState(null);
  const [error, setError] = useState("");

  const { app, error: unreachable } = useApp({
    appInfo: { name: `opencloud-${name}`, version: "1.0.0" },
    capabilities: {},
    // before connecting, the host may send the result right after
    onAppCreated: (app) => {
      app.ontoolresult = (r) => {
        if (r.isError || !r.structuredContent) {
          setError(r.content?.find((c) => c.type === "text")?.text ?? "OpenCloud gave nothing to show.");
          return;
        }
        setResult(r.structuredContent);
      };
      // a change carries only what changed, the SDK merges it into the host context
      app.onhostcontextchanged = () => theme(app.getHostContext());
    },
  });

  useEffect(() => {
    if (app) {
      theme(app.getHostContext());
    }
  }, [app]);

  return {
    app,
    result,
    error: error || (unreachable ? `The view could not reach its host: ${unreachable.message}` : ""),
  };
};
