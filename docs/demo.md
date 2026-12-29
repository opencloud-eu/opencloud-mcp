# Demo

`compose.yaml` runs a demo on this machine: OpenCloud, Rauthy as its provider, this server with
sign-in per request, [LibreChat](https://github.com/danny-avila/LibreChat) as a chat client,
[Collabora Online](https://www.collaboraonline.com) for `open_in_app` and `create_document`, and
[Apache Tika](https://tika.apache.org), so that search finds the words inside documents.
Every password is `demo`. Plain HTTP with public secrets: local use only.

1. `cp .env.example .env` and fill in the model API.

2. `mise run demo`: all of it in the foreground, Ctrl-C stops it and the data stays
3. Open http://localhost and sign in as `alice@example.com` / `demo`. A new chat starts with the
   model spec OpenCloud, which has the MCP server opencloud selected; on its first use, sign in at
   Rauthy with the same `alice@example.com` / `demo`. Another model of the API needs opencloud
   picked in the chat's MCP menu. A tool with a [view](tools.md#views), such as `get_space`,
   leaves an **Open app** button below the answer.

Things to ask as alice, each on the seed below:

- "I'm back from holiday. Show me my to-do list."
- "Show me my spaces." Then click through Marketing to `campaigns/spring-2026/brief.md` in the
  view, without the model.
- "Do I have any notifications, and what did others share with me?" bob's handover.
- "What are my favorites?"
- "Who did what in my folder trip-lisbon lately?"
- "Which receipts did I file this year?" Then "Which tags are there?"
- "Read me just the section on what we pay back from the expenses guide in the Handbook."
- "Show me the hero image of the spring campaign in Marketing."
- "What changed in the release checklist of Engineering?" Then "Restore the first version."
- "I deleted a draft a while ago, bring it back."
- "Create a packing list for the workshop in my folder trip-lisbon and tag it lisbon." Then
  "Share the packing list with carol, read only."
- "Create a project space "Lisbon Workshop" with 5 GB and let bob edit it." Then "Create a
  document "Workshop agenda" in the space Lisbon Workshop and open it in Collabora."
- "I need the 2025 archive again, enable it."
- "Delete the January hosting invoice." alice only views Finance, so OpenCloud refuses.

As bob, on the folder alice shares with him:

- "When does the hotel in Lisbon expect us, and what is the booking reference?"
- "Add a note to the Lisbon trip that I arrive a day later."

`mise run demo:reset` brings back what these changed.

| Address                     | What        | Sign in                                                |
| --------------------------- | ----------- | ------------------------------------------------------ |
| http://localhost            | LibreChat   | `alice@example.com`, `demo`                            |
| http://cloud.localhost      | OpenCloud   | `alice@example.com` or `bob@example.com`, `demo`       |
| http://id.localhost/auth/v1 | Rauthy      | `admin@localhost`, `demo`                              |
| http://mcp.localhost/mcp    | this server | through LibreChat, or `mise run demo:tokens`           |
| http://collabora.localhost  | Collabora   | through OpenCloud                                      |
| http://sandbox.localhost    | the views   | none, LibreChat frames them                            |

A [Caddy](https://caddyserver.com) proxy on `127.0.0.1:80` serves all of them, so port 80 must be
free. Open each address exactly as written: OpenCloud's web UI loads its config from
`cloud.localhost` and fails under another name with "Missing or invalid config", and Rauthy lets
a dynamically registered client such as LibreChat redirect to plain HTTP on `localhost` only,
which is why LibreChat has no name of its own. For the same reason LibreChat keeps its own
sign-in: its OpenID login takes no plain HTTP provider.

Rauthy takes its clients from `compose/rauthy/bootstrap` on the first start only; after a change
there, `mise run demo:reset` starts the demo afresh.

In a second terminal, while it runs:

``` console
mise run demo:tokens   # alice's and bob's app tokens as exports
mise run demo:reset    # stops it and deletes the data and the server's image
```

To work on the server, split the demo: `mise run demo:env` runs the rest in the foreground, and
`mise run demo:mcp` beside it rebuilds the server with its log. Ctrl-C and `demo:mcp` again takes a
change; OpenCloud, Rauthy and LibreChat stay up.

Collabora signs its requests to OpenCloud with a WOPI proof key, made once by
`collabora-proof-key` and kept in a volume.

`DEFAULT_MODELS` takes several models, comma separated, and lists them even when the API's
`/models` names none, as a gateway's wildcard route does. `OPENAI_API_HEADERS` adds headers, like
`{"x-example":"demo"}`. Compose writes all of it into LibreChat's config on every
`docker compose up`, with this server as an MCP server behind OAuth 2.1; LibreChat registers
itself at Rauthy through the server's protected resource metadata.

alice and bob each get an app token valid for a hundred years, made once and kept in a volume;
`mise run demo:tokens` prints them as two `export` lines, alice as `OPENCLOUD_USER` and
bob as `OPENCLOUD_PEER_USER`, ready for basic auth, stdio or the live test. carol and dave sign in
too, with the same password `demo`, so they can be shared with.

OpenCloud's `admin` seeds the rest on the first start, from the files in `compose/opencloud/seed/`,
a folder per space:

| Space        | Members                                                     | Shows                                                               |
| ------------ | ----------------------------------------------------------- | ------------------------------------------------------------------- |
| Handbook     | alice manages, bob views                                    | guides and policies, tags, full-text search                         |
| Engineering  | carol manages, the group Engineering edits, bob views       | ADRs tagged by status, `releases/checklist.md` with four versions   |
| Marketing    | bob manages, alice edits                                    | images, a CSV, tags, a public link to `assets/`, password `Demo-Pass-2026!` |
| Finance      | dave manages, alice views                                   | tagged invoices, a quota 92% full                                   |
| Archive 2025 | alice manages                                               | a disabled space                                                    |

Every project space has a readme and an image. alice is a space admin, who may create project
spaces; bob is in the group Support, alice and carol in Engineering. The groups are Rauthy's too:
OpenCloud sets a person's groups to the `groups` claim at every sign-in by OpenID Connect, so a
group only the seed knows loses its members, and the server asks for the scope `groups` with
`OPENCLOUD_MCP_OIDC_SCOPES` ([Sign-in](sign-in.md#scopes)). alice's personal space has
notes, a to-do list, `trip-lisbon/` with its `bookings/`, which bob may edit, `old-draft.md` in the trash, and her
favorites `todo.md` and Handbook's `guides/onboarding.md`; bob shares his `support-handover.md`
with her, which she finds in her notifications. A space that is there already is left
as it is; `mise run demo:reset` starts the seed over, and is needed for new users and groups, as
Rauthy takes them only on its first start.

To work on the server itself, run only OpenCloud and its provider, and the server from source on
port 9202:

``` console
docker compose up opencloud app-tokens
OPENCLOUD_URL=http://cloud.localhost OPENCLOUD_MCP_OIDC_ISSUER=http://id.localhost/auth/v1/ \
OPENCLOUD_MCP_RESOURCE=http://mcp.localhost:9202/mcp OPENCLOUD_MCP_OIDC_CLIENT_ID=opencloud-mcp \
OPENCLOUD_MCP_OIDC_CLIENT_SECRET=local-compose-opencloud-mcp-client-secret-that-is-64-characters- \
OPENCLOUD_MCP_OIDC_SCOPES='openid profile email groups' \
  go run ./cmd/opencloud-mcp --listen 127.0.0.1:9202
```
