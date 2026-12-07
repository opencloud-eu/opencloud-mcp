# Sign-in

With sign-in per request every HTTP request carries its own credentials; nothing is kept from one
request to the next, so there is no session to bind a user to.

- `Authorization: Basic base64(user:app token)`: the app token goes to OpenCloud as that user.
- `Authorization: Bearer <access token>`: MCP authorization (revision 2025-11-25 and later), with
  this server as the resource server only. The token must be signed by the provider's keys, name
  it as issuer, not be expired, and name this server as its audience: `--oidc-client-id`, or
  `--resource` when it is set. It is never passed on:
  the server exchanges it at the provider (RFC 8693, its own client id and secret, `resource` =
  the OpenCloud address) for a token issued for OpenCloud, and calls OpenCloud with that.

| Request                                             | Answer                                                                                              |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| no credentials                                      | `401`, `WWW-Authenticate: Bearer resource_metadata="..."` (with OIDC; plain `Bearer` without `--resource`) and `Basic realm="opencloud-mcp"` |
| a malformed, foreign, expired or wrong-audience token | `401`, same challenges                                                                            |
| credentials OpenCloud refuses                       | `401` on the client's first request (`server/discover` or `initialize`), checked by listing the spaces |
| a token the provider will not exchange              | `401`                                                                                               |

The protected resource metadata (RFC 9728) is at `/.well-known/oauth-protected-resource`: the
resource, the provider as authorization server, and the scopes of `--oidc-scopes`. It is there
only with `--resource`: an MCP client that discovers where to sign in needs it, one that already
has the person's token from the same provider, like an assistant that signs its users in there,
does not.

### Scopes

An MCP client asks the provider for the scopes the metadata names, and the exchanged token keeps
them unless `--oidc-exchange-scope` asks for others ([authentik](#authentik)), so they must bring
every claim OpenCloud reads: the same as OpenCloud's `WEB_OIDC_SCOPE`,
`openid profile email` by default. With `PROXY_AUTOPROVISION_ACCOUNTS` OpenCloud sets a person's
groups to the token's `groups` claim at every sign-in (`PROXY_AUTOPROVISION_CLAIM_GROUPS`), so a
token without it takes them out of every group; there `--oidc-scopes` needs the scope that brings
the claim, like `openid profile email groups`.

OpenCloud's proxy takes a bearer token from its configured issuer: it checks the JWT's signature,
its audience when `PROXY_OIDC_AUDIENCES` is set, and then asks the userinfo endpoint who it is
(`services/proxy/pkg/middleware/oidc_auth.go`, `pkg/oidc/client.go`). Behind it the provider must
therefore issue tokens for OpenCloud on exchange. OpenCloud's built-in provider cannot: it knows
only the authorization code and refresh token grants and no dynamic client registration
(`services/idp`). The [demo](demo.md) uses [Rauthy](https://github.com/sebadob/rauthy), which does
both; any provider with RFC 8693 exchange and RFC 8707 resources works the same way.

## Without a provider of its own

With OpenCloud's built-in provider, or any setup where the provider cannot exchange tokens, the
server takes app tokens only: stdio, HTTP as one user, or HTTP with sign-in per request and
`Authorization: Basic` alone, without the four OpenID Connect settings. OpenCloud 9.0.0 runs its
auth-app service and takes app tokens (`PROXY_ENABLE_APP_AUTH`) by default; each person, or an
admin for a service account, makes a token as [Configuration](configuration.md#app-tokens) shows.

App tokens stay useful beside a provider too: for stdio, for a client without MCP authorization,
and for an automated client. People with a client that does MCP authorization need none.

## Another provider

What the server asks of a provider, in the order a sign-in meets it:

- discovery: OpenID Connect or RFC 8414 metadata at the issuer, with the token endpoint and the
  keys; `--oidc-issuer` is the issuer exactly as the metadata names it.
- the MCP client's registration: dynamic (RFC 7591), a client ID metadata document, or a client
  made by hand that the MCP client is configured with; plain HTTP redirects only where the
  provider allows them.
- the MCP client's token: a signed JWT whose `aud` holds `--oidc-client-id` or `--resource`, the
  latter from the RFC 8707 `resource` the client sends or a fixed audience.
- the exchange: this server's confidential client (`--oidc-client-id` and its secret) may exchange
  that token (RFC 8693, subject and requested type `access_token`); the server sends
  `resource` = the OpenCloud address.
- OpenCloud's side: `OC_OIDC_ISSUER` is the same issuer, `PROXY_OIDC_AUDIENCES` (if set) holds an
  audience of the exchanged token, and the provider's userinfo answers for the exchanged token,
  with the claim `PROXY_USER_OIDC_CLAIM` names.

### Keycloak

From Keycloak's guides for 26.6 and later
([MCP](https://www.keycloak.org/securing-apps/mcp-authz-server),
[token exchange](https://www.keycloak.org/securing-apps/token-exchange)); the exchange was run
against Keycloak 26.8 without any feature switched on:

- Keycloak names clients as audiences, not addresses: it ignores the `resource` a client asks
  for, unless the experimental `--features=resource-indicators` is on. This server takes a token
  that names `--oidc-client-id`, so no feature is needed.
- the MCP clients' tokens name `opencloud-mcp` when the person has a role of that client: give
  the client a role, like `user`, and the people or groups that may use the server that role.
  Keycloak's Audience Resolve (client scope `roles`) adds the client to every token of a client
  that may see the role, which every client may unless its Full Scope Allowed is off. Keycloak's
  standard exchange takes only a token whose `aud` holds the client that exchanges it, so a person
  without the role is refused there too.
- which clients may use the server: every client whose tokens carry the role. With Keycloak's
  default, Full Scope Allowed on, that is every client of the realm: any of them can send a
  person's token here and the server acts as that person in OpenCloud, even a client whose own
  tokens OpenCloud refuses (`PROXY_OIDC_AUDIENCES`). Turn Full Scope Allowed off on the clients
  of the realm, and let the role reach only the clients meant to use the server, through a client
  scope that carries it (a role scope mapping) assigned to just those clients.
- this server's client: confidential, with Standard token exchange switched on
  (`token-exchange-standard:v2` is on by default). Without `--oidc-exchange-audience` Keycloak
  ignores the `resource` the server sends and exchanges without an audience, which is enough for
  an OpenCloud that does not check `PROXY_OIDC_AUDIENCES`. Keycloak grants an audience only of a
  client the person has a role of, or one an Audience mapper on this server's client adds.
- the exchanged token: set `--oidc-exchange-scope openid profile email`; without `openid` in it
  Keycloak's userinfo answers `403` and OpenCloud refuses the token.
- registration: dynamic registration through the Client Registration policies of anonymous
  access (Trusted Hosts, Allowed Client Scopes), or client ID metadata documents with
  `--features=cimd` and a client policy with the `client-id-metadata-document` executor. The
  anonymous policies turn Full Scope Allowed off for the clients that register (Full Scope
  Disabled), so their tokens name `opencloud-mcp` only with a role scope mapping of its role, or
  a client scope with one that the policies allow.

### authentik

From authentik 2026.8's token exchange (`authentik/providers/oauth2/token/token_exchange.py`):

- authentik takes the target of an exchange only as `audience`, the client id of OpenCloud's
  provider, and refuses `resource` with `invalid_target`: set `--oidc-exchange-audience` to that
  client id.
- without `scope` the exchanged token carries none, and OpenCloud then learns no user name from
  the userinfo endpoint: set `--oidc-exchange-scope` to what OpenCloud's provider maps, like
  `openid profile email`.
- the MCP clients' token: authentik sets `aud` to the client id, so the MCP clients' provider
  takes `--resource` as its client id. authentik has no dynamic registration; the MCP client is
  configured with that client id and its secret.
- this server's client: a confidential provider with the token exchange grant, bound to an
  application, with the MCP clients' provider among its federated OAuth2/OpenID providers.
- OpenCloud's provider lists this server's provider among its federated providers, which lets it
  mint tokens for OpenCloud; the user must pass OpenCloud's application policies too.
