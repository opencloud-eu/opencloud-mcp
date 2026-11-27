// the MCP Apps views: the component of internal/tools/ui/src that VIEW names, on the page all
// views share, built into one HTML file with everything inline for go:embed; mise run ui builds
// each component
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import tailwindcss from "@tailwindcss/vite";
import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";

const view = process.env.VIEW;
if (!view) {
  throw new Error("VIEW names the component of internal/tools/ui/src to build");
}

const src = resolve(import.meta.dirname, "internal/tools/ui/src");

// OpenCloud's light and dark colors, from the theme of the release that go.mod pins
const opencloud = JSON.parse(execFileSync("go", ["mod", "download", "-json", "github.com/opencloud-eu/opencloud"])).Dir;
const theme = JSON.parse(readFileSync(`${opencloud}/services/web/assets/themes/opencloud/theme.json`));
const roles = Object.fromEntries(theme.clients.web.themes.map((t) => [t.isDark ? "dark" : "light", t.designTokens.roles]));

// the design system inlines its Inter font as data: URIs, which a host's CSP refuses to load (font-src
// takes origins only), so the views drop it and take the host's font
const noFonts = {
  name: "no-fonts",
  enforce: "post",
  generateBundle(_, bundle) {
    for (const file of Object.values(bundle)) {
      if (file.type === "asset" && file.fileName.endsWith(".css")) {
        file.source = String(file.source).replace(/@font-face\{[^}]*\}/g, "");
      }
    }
  },
};

export default defineConfig({
  root: src,
  plugins: [vue(), tailwindcss(), noFonts, viteSingleFile({ outputFileName: `${view}.html` })],
  resolve: { alias: { view: `${src}/${view}.vue` } },
  define: { OPENCLOUD_ROLES: JSON.stringify(roles) },
  logLevel: "warn",
  build: {
    rolldownOptions: {
      input: `${src}/index.html`,
      // vue3-gettext's entry carries its .po tooling, whose fs a view never reaches
      onLog(level, log, handler) {
        if (!log.message.includes("node_modules/pofile/")) {
          handler(level, log);
        }
      },
    },
    outDir: resolve(import.meta.dirname, "internal/tools/ui/dist"),
    emptyOutDir: false,
  },
});
