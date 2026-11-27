// what every view shares: the connection to the host, the tool result it sends, OpenCloud's colors
// in the host's light or dark, and the host's font, as a view brings none
import { App, applyHostFonts } from "@modelcontextprotocol/ext-apps";
import { applyCustomProp } from "@opencloud-eu/design-system/helpers";
import { ref } from "vue";

const theme = (ctx) => {
  const scheme = ctx?.theme === "dark" ? "dark" : "light";
  for (const [role, color] of Object.entries(OPENCLOUD_ROLES[scheme])) {
    applyCustomProp(`role-${role.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`, color);
  }
  document.documentElement.style.colorScheme = scheme;
  document.documentElement.dataset.colorScheme = scheme;

  if (ctx?.styles?.css?.fonts) {
    applyHostFonts(ctx.styles.css.fonts);
  }
  const font = ctx?.styles?.variables?.["--font-sans"];
  if (font) {
    applyCustomProp("font-family", font);
  }
};

// useView connects the view name to its host: result is the tool's structuredContent once it
// comes, error what went wrong instead
export const useView = (name) => {
  const result = ref(null);
  const error = ref("");

  const app = new App({ name: `opencloud-${name}`, version: "1.0.0" }, {}, { autoResize: true });

  app.ontoolresult = (r) => {
    if (r.isError || !r.structuredContent) {
      error.value = r.content?.find((c) => c.type === "text")?.text ?? "OpenCloud gave nothing to show.";
      return;
    }
    result.value = r.structuredContent;
  };

  // a change carries only what changed, the SDK merges it into the host context
  app.onhostcontextchanged = () => theme(app.getHostContext());

  theme();
  app
    .connect()
    .then(() => theme(app.getHostContext()))
    .catch((err) => {
      error.value = `The view could not reach its host: ${err.message}`;
    });

  return { app, result, error };
};
