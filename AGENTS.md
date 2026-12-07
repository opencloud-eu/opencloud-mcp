# opencloud-mcp

An MCP server for OpenCloud in Go. The user-facing docs are in `README.md` and `docs/`.

## Tasks

Everything runs through mise (`mise.toml`):

- `mise run build`, `mise run lint`, `mise run test`
- `mise run test:live`: all tests, the live ones against the demo as alice, with bob as the second user
- `mise run demo`: the compose demo in the foreground; `demo:tokens` and `demo:reset` beside it;
  `demo:env` and `demo:mcp` split it, to rebuild the server alone

Run golangci-lint through mise (`mise exec -- golangci-lint run ./...`); a system binary may be
older than the config.

## Layout

- `cmd/opencloud-mcp`: flags, environment, stdio and HTTP serving
- `internal/opencloud`: the client of OpenCloud (LibreGraph, WebDAV, OCS, app provider), its
  errors classed (`ErrNotFound`, `ErrDenied`, ...); `opencloudtest` is the fake OpenCloud of the
  unit tests
- `internal/tools`: the MCP tools, resources, completion and subscriptions; the toolsets and
  what registers each are in `tools.go`
- `internal/signin`: app tokens and OpenID Connect per request, the token exchange
- `internal/kql`: the search query language, OpenCloud's parity report and parser
- `internal/document`: documents as text and their sections
- `compose*`, `compose/`: the demo

## Working here

- Behavior of OpenCloud goes into the fake only once it is seen on a real one: probe the demo,
  then mirror it, then cover it with a live test in `internal/opencloud/live_test.go`.
- OpenCloud quirks (a 500 for an unknown trash key, a 400 for tags already there, ...) are
  handled in the client, with a one-line comment saying what OpenCloud answers.
- A new tool goes into the `kinds` map of `internal/tools/tools_test.go` and the tables of
  `docs/tools.md`; its annotations (`readOnly`, `adds`, `changes`) decide `--read-only`.
- A change of a tool's name, description or schema needs `go test ./internal/tools -run
  TestTheClientsOnTheTypeScriptSDKGetTheToolList -update`: `src/tools.test.js` parses the tool
  lists of `testdata/tools` with both TypeScript SDKs of MCP, which refuse what the Go SDK takes
  (a schema `true`, from a field of `any` without a description, drops every tool in LibreChat).
- goconst makes a string used three times a constant; gocyclo stops at 35.
- App tokens are words with spaces: quote them in the shell.

## Moving to another OpenCloud release

The release is pinned in several places that move together:

1. `internal/kql/version`, then `mise run kql` for its parity report
2. `github.com/opencloud-eu/opencloud` in `go.mod`, the pseudo-version of the release tag (the
   module has no major version path): `go get github.com/opencloud-eu/opencloud@<tag commit>`
3. `github.com/opencloud-eu/libre-graph-api-go` at the version that release's `go.mod` names
4. the `opencloudeu/opencloud-rolling` image in `compose.yaml`
5. "Tested with OpenCloud ..." in `README.md`

Then `mise run demo:reset`, `mise run demo` and, beside it, `mise run test:live`.

The Go version is in `mise.toml` and in `GO_VERSION` of the `Dockerfile`; they move together. CI
takes Go and golangci-lint from `mise.toml` too, through the `jdxcode/mise` image of `.woodpecker/`.
The `go` line of `go.mod` stays out of this: it is the least Go the dependencies need, and `go get`
and `go mod tidy` raise it with them, so it is never moved by hand.

## CI and releases

Woodpecker runs `.woodpecker/` with the mise tasks. On every PR and push to main: `test` (tidy,
lint, unit and live tests, the live ones against `opencloud-rolling:daily`), and beside it `build`
and `container`, which builds the image for amd64 and arm64 without pushing it. `release` keeps
the next-release PR of ready-release-go up to date on main, and on its tag puts the binaries of
`mise run dist` and the MCP bundle of `mise run mcpb` (`mcpb/`) on the GitHub release; on the
same tag `container` pushes the image to Docker Hub and Quay. A tag runs nothing else: everything
reaches main through a tested PR. The PR title and its `Type:*` label are the changelog entry
(`release-config.ts`).

## Views (MCP Apps)

- A view is a React component `internal/tools/ui/src/views/<name>.jsx`. All views share
  `index.html` and `main.jsx` in `src`; `mise run ui` builds each with Vite and
  vite-plugin-singlefile into `ui/dist/<name>.html`, which `go:embed` takes. The build is
  gitignored, so every Go task depends on `ui`.
- `src/shared` holds what views share and is no view: `useView` (host, result, theme, font),
  `useCall` (a tool call, failed or not run), `ViewHeader` (title, actions, back and refresh in one
  place), `ViewFrame` (waiting and error), `Nothing` (an empty list), `Text` (a document, markdown or not),
  `space.js`, `Quota` and `SpaceImage` (a space's kind, quota and picture). A view fetches nothing,
  so a space's own image shows nothing there.
- LibreChat asks before every tool a view calls, not before a resource it reads: what a view only
  reads goes through `readServerResource` where a resource has it, like Read of a document.
- What lists spaces, folders or files goes into the one view `browser`, its pages in
  `src/browser`: LibreChat shows one view at a time, so a second view of the same kind would make
  the model open several. A new tool of that kind adds a page and its shape to `pageOf` in
  `views/browser.jsx`; a view of its own is for what reads differently, like people or a timeline.
- The components are shadcn/ui on Base UI (`components.json`, style base-nova) in
  `src/components/ui`, copied in and ours to change: `npx shadcn add <name>` adds one. A component
  comes with the first view that needs it. `@` is `src`, in `vite.config.js` and `jsconfig.json`.
- A word a view shows goes through `t` of react-i18next, into `src/locales/en.json` and `de.json`
  both; `src/shared/i18n.js` follows the host's locale, and a new language is a file and a line there.
- `main.css` maps OpenCloud's color roles onto shadcn's variables (`--primary`, `--muted`, ...);
  the roles shadcn has no name for are Tailwind colors of their own (`bg-error-container`).
- The colors are OpenCloud's light and dark roles: `vite.config.js` reads them from the
  `theme.json` of the release go.mod pins, and `useView` sets them as `--oc-role-*` from the host's
  theme.
- The image takes the build from the context: `mise run image`, not a bare `docker build`.
- Each view's default export is the host shell, `<Name>View` the rendering the tests use. A tool
  that gets a view needs a step in `internal/tools/shapes_test.go` (it fails without one), then
  `-update`; a browser tool also goes into `pages` of `src/views.test.jsx`.
- `--views` and a client without MCP Apps take a tool's view away through `withoutView`: it drops
  `_meta.ui` and cuts `inView` or `textInView` off the end of the description, so a tool's
  description says its view last, with one of the two.
