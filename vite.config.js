// the MCP Apps views: the component of internal/tools/ui/src/views that VIEW names, on the page
// all views share, built into one HTML file with everything inline for go:embed; mise run ui
// builds each component, and mise run test tests them all with Vitest
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";

const view = process.env.VIEW;
if (!view && !process.env.VITEST) {
  throw new Error("VIEW names the component of internal/tools/ui/src/views to build");
}

const src = resolve(import.meta.dirname, "internal/tools/ui/src");

// OpenCloud's light and dark colors, from the theme of the release that go.mod pins
const opencloud = JSON.parse(execFileSync("go", ["mod", "download", "-json", "github.com/opencloud-eu/opencloud"])).Dir;
const theme = JSON.parse(readFileSync(`${opencloud}/services/web/assets/themes/opencloud/theme.json`));
const roles = Object.fromEntries(theme.clients.web.themes.map((t) => [t.isDark ? "dark" : "light", t.designTokens.roles]));

export default defineConfig({
  root: src,
  plugins: [react(), tailwindcss(), viteSingleFile({ outputFileName: `${view}.html` })],
  // "@" is shadcn's alias of src, as jsconfig.json tells its CLI
  resolve: { alias: { view: `${src}/views/${view}.jsx`, "@": src } },
  define: { OPENCLOUD_ROLES: JSON.stringify(roles) },
  logLevel: "warn",
  // the results of the tools come from the Go test that writes them, see internal/tools/shapes_test.go
  test: { environment: "jsdom", include: ["**/*.test.{js,jsx}"] },
  build: {
    rolldownOptions: {
      input: `${src}/index.html`,
    },
    outDir: resolve(import.meta.dirname, "internal/tools/ui/dist"),
    emptyOutDir: false,
  },
});
