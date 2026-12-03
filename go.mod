module github.com/opencloud-eu/opencloud-mcp

go 1.26.0

require (
	github.com/coreos/go-oidc/v3 v3.21.0
	github.com/ledongthuc/pdf v0.0.0-20261020125853-5e46805f718e
	github.com/modelcontextprotocol/go-sdk v1.8.0
	// the version the go.mod of the tested OpenCloud release names, the tags lag behind
	github.com/opencloud-eu/libre-graph-api-go v1.0.9-0.20261016073229-17ed3d5dd346
	// the tag v9.0.0, the module path has no /v9
	github.com/opencloud-eu/opencloud v1.1.1-0.20261027141557-b8d51b27abf8
	github.com/studio-b12/gowebdav v0.13.0
	golang.org/x/net v0.61.0
)

require (
	github.com/go-jose/go-jose/v4 v4.1.6 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/oauth2 v0.37.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.51.0 // indirect
)

// the head of ledongthuc/pdf#61, unmerged: a font's ToUnicode before its encoding
replace github.com/ledongthuc/pdf => github.com/ajroetker/pdf v0.0.0-20261020222828-2a3071457411
