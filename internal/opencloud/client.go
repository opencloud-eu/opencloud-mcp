// Package opencloud is a client for the users of one OpenCloud: spaces, folders and favorites
// through LibreGraph, the content of files and OpenCloud's own search through WebDAV, every request
// signed in as that user and held to the configured instance.
package opencloud

import (
	"context"
	"crypto/aes"
	"crypto/tls"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	libregraph "github.com/opencloud-eu/libre-graph-api-go"
	"github.com/studio-b12/gowebdav"
)

// MaxRead bounds how many bytes a read takes from a file.
const MaxRead = 32 << 20

// Config is how to reach one OpenCloud.
type Config struct {
	// URL is the instance, like https://cloud.example.com.
	URL string
	// InsecureTLS skips certificate checks, for a local instance's own certificate only.
	InsecureTLS bool
	// Timeout bounds every request; a minute when zero.
	Timeout time.Duration
}

// Cloud is one OpenCloud, reached as any of its users.
type Cloud struct {
	base    *url.URL
	tr      http.RoundTripper
	timeout time.Duration
}

// Client reaches one OpenCloud as one user.
type Client struct {
	base string
	// who names the user in what a model reads
	who      string
	sentence string
	http     *http.Client
	graph    *libregraph.APIClient
}

// Space is a space the user sees.
type Space struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
	// ETag is the etag of the space's root, which moves with anything inside the space.
	ETag string `json:"etag,omitempty"`
	// Disabled is a project space its manager disabled, see DisableSpace.
	Disabled bool `json:"disabled,omitempty"`
	// web is the address of the web UI in the space's own link, see Client.Web
	web string
	// Vault is a project space the web app encrypts end to end, or what is shared of one: its
	// names and contents reach this server encrypted, see Readable.
	Vault bool `json:"vault,omitempty"`
	// shared is the folder a mountpoint, a folder others share with the user, shows; nil in any
	// other space
	shared *sharedFolder
}

// sharedFolder is a shared folder in its owner's space.
type sharedFolder struct {
	// drive is the owner's space, id the folder's, path the folder's path there
	drive, id, path string
}

// space is the drive as a Space.
func space(d libregraph.Drive) Space {
	root := d.GetRoot()
	deleted := root.GetDeleted()
	web, _, _ := strings.Cut(d.GetWebUrl(), "/f/")
	sp := Space{
		ID: d.GetId(), Name: d.GetName(), Type: d.GetDriveType(), Description: d.GetDescription(), ETag: root.GetETag(),
		Disabled: deleted.GetState() == "trashed", Vault: d.GetLibreGraphContentType() == vaultType, web: web,
	}

	// a mountpoint's root has no etag, the shared folder's has
	if r, ok := root.GetRemoteItemOk(); ok && sp.Type == "mountpoint" {
		drive, _, _ := strings.Cut(r.GetId(), "!")
		sp.shared = &sharedFolder{drive: drive, id: r.GetId(), path: strings.Trim(r.GetPath(), "/")}

		if sp.ETag == "" {
			sp.ETag = r.GetETag()
		}

		// the mountpoint may be named "<name> (1)", its remote item keeps the name
		sp.Vault = strings.HasPrefix(r.GetDriveAlias(), "project/") && encrypted(r.GetName())
	}

	return sp
}

// vaultType is the content type OpenCloud gives a vault's drive.
const vaultType = "application/vnd.opencloud.vault"

// vaultNames is how the web app writes the encrypted names of a vault, as rclone's crypt does.
var vaultNames = base32.NewEncoding("0123456789abcdefghijklmnopqrstuv").WithPadding(base32.NoPadding)

// encrypted reports whether name has the shape of a vault's names, whole AES blocks in vaultNames.
// It is all a share tells of its vault: OpenCloud gives the recipient no content type.
func encrypted(name string) bool {
	b, err := vaultNames.DecodeString(name)

	return err == nil && len(b) > 0 && len(b)%aes.BlockSize == 0 && vaultNames.EncodeToString(b) == name
}

// Readable is nil for a space whose files the tools can work with, an ErrVault for a vault.
func (s Space) Readable() error {
	if s.Vault {
		return fail(ErrVault, "the space %s is a vault, encrypted end to end: only OpenCloud's web app opens it with its password, this server sees its names and contents encrypted", s.Name)
	}

	return nil
}

// HasTrash reports whether the space has a trash of its own; the Shares space and a share received
// have none, what is deleted in a share is in the trash of the space it is shared from.
func (s Space) HasTrash() bool { return s.Type != "virtual" && s.Type != "mountpoint" }

// Entry is a file or folder of a space.
type Entry struct {
	Path     string    `json:"path"`
	Folder   bool      `json:"folder,omitempty"`
	Size     int64     `json:"size,omitempty"`
	MIMEType string    `json:"mimeType,omitempty"`
	Modified time.Time `json:"modified,omitzero"`
	Tags     []string  `json:"tags,omitempty"`
	// Link opens it in OpenCloud's web UI.
	Link string `json:"link,omitempty"`
	// ETag moves with the file's content, and for a folder with anything inside it.
	ETag string `json:"-"`
}

// New is the OpenCloud cfg names.
func New(cfg Config) (*Cloud, error) {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(cfg.URL), "/"))
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" || base.User != nil {
		return nil, errors.New("the OpenCloud URL must be an address like https://cloud.example.com")
	}

	tr := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // the standard library's default
	if cfg.InsecureTLS {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // opted into for a local instance's own certificate
	}

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = time.Minute
	}

	return &Cloud{base: base, tr: tr, timeout: timeout}, nil
}

// URL is the instance's address, without a trailing slash.
func (c *Cloud) URL() string { return c.base.String() }

// AppToken is a client signed in as user with the user's app token, by basic auth.
func (c *Cloud) AppToken(user string, token Secret) (*Client, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		return nil, errors.New("no user is set, the account the app token belongs to")
	}

	if token == "" {
		return nil, errors.New("no app token is set")
	}

	return c.client(user, "the app token of "+user, func(r *http.Request) { r.SetBasicAuth(user, token.Reveal()) }), nil
}

// Bearer is a client signed in with an access token OpenCloud's identity provider issued for
// OpenCloud; who names the user in errors.
func (c *Cloud) Bearer(who string, token Secret) *Client {
	return c.client(who, "the sign-in of "+who, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token.Reveal()) })
}

func (c *Cloud) client(who, credential string, sign func(*http.Request)) *Client {
	hc := &http.Client{Timeout: c.timeout, Transport: &guard{origin: c.base, sign: sign, next: c.tr}}

	gc := libregraph.NewConfiguration()
	gc.Servers = libregraph.ServerConfigurations{{URL: c.base.String() + "/graph"}}
	gc.HTTPClient = hc

	return &Client{base: c.base.String(), who: who, sentence: credential, http: hc, graph: libregraph.NewAPIClient(gc)}
}

// Who names the user the client is signed in as.
func (c *Client) Who() string { return c.who }

// Spaces are the spaces the user sees, by LibreGraph's GET /me/drives.
func (c *Client) Spaces(ctx context.Context) ([]Space, error) {
	infos, err := c.SpaceInfos(ctx)
	if err != nil {
		return nil, err
	}

	spaces := make([]Space, 0, len(infos))
	for _, i := range infos {
		spaces = append(spaces, i.Space)
	}

	return spaces, nil
}

// Web is the address of OpenCloud's web UI as the links of its spaces have it, which the client may
// reach at another one, like a container's; without a link it is the client's own.
func (c *Client) Web(spaces []Space) string {
	for _, sp := range spaces {
		if sp.web != "" {
			return sp.web
		}
	}

	return c.base
}

// SpaceInfos are the spaces the user sees with their quota, readme, image and link, by LibreGraph's
// GET /me/drives, which gives them all.
func (c *Client) SpaceInfos(ctx context.Context) ([]SpaceInfo, error) {
	drives, resp, err := c.graph.MeDrivesApi.ListMyDrives(ctx).Execute()
	if resp != nil {
		// the client has read the body already; closing it is only good form
		defer resp.Body.Close()
	}

	switch {
	case resp != nil && resp.StatusCode == http.StatusUnauthorized:
		return nil, c.refused()
	case errors.Is(err, ErrForeignOrigin):
		return nil, err
	case err != nil:
		return nil, fmt.Errorf("listing the spaces: %w", err)
	}

	infos := make([]SpaceInfo, 0, len(drives.GetValue()))
	for _, d := range drives.GetValue() {
		infos = append(infos, info(d, Space{}))
	}

	return infos, nil
}

// Space is the space ref names: its id, else its name in any case, among Spaces.
func (c *Client) Space(ctx context.Context, ref string) (Space, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return Space{}, fail(ErrSpaceNotFound, "no space is given; name one of the spaces %s sees", c.who)
	}

	spaces, err := c.Spaces(ctx)
	if err != nil {
		return Space{}, err
	}

	if i := slices.IndexFunc(spaces, func(s Space) bool { return s.ID == ref }); i >= 0 {
		return spaces[i], nil
	}

	var named []Space

	for _, s := range spaces {
		if strings.EqualFold(s.Name, ref) {
			named = append(named, s)
		}
	}

	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return Space{}, fail(ErrSpaceNotFound, "there is no space named %q that %s sees", ref, c.who)
	}

	ids := make([]string, len(named))
	for i, s := range named {
		ids[i] = s.ID
	}

	return Space{}, fail(ErrSpaceNotFound, "%d spaces are named %q; name one by its id: %s", len(named), ref, strings.Join(ids, ", "))
}

// Read is the content of a file of the space, up to MaxRead bytes, by a WebDAV GET.
func (c *Client) Read(_ context.Context, sp Space, p string) ([]byte, error) {
	p, err := filePath(p)
	if err != nil {
		return nil, err
	}

	rc, err := c.dav(sp).ReadStream("/" + p)
	if err != nil {
		return nil, c.explain(err, sp, p)
	}
	defer rc.Close()

	b, err := io.ReadAll(io.LimitReader(rc, MaxRead+1))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", p, err)
	}

	if len(b) > MaxRead {
		return nil, fail(ErrTooLarge, "%s is larger than the %d MiB a read takes", p, MaxRead>>20)
	}

	return b, nil
}

// Head is the first n bytes of a file of the space, or all of a shorter one, by a WebDAV GET with a
// range.
func (c *Client) Head(_ context.Context, sp Space, p string, n int64) ([]byte, error) {
	p, err := filePath(p)
	if err != nil {
		return nil, err
	}

	rc, err := c.dav(sp).ReadStreamRange("/"+p, 0, n)
	if err != nil {
		return nil, c.explain(err, sp, p)
	}
	defer rc.Close()

	b, err := io.ReadAll(io.LimitReader(rc, n))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", p, err)
	}

	return b, nil
}

// Write creates the file p in the space with its folders, or replaces it, by WebDAV MKCOL and PUT.
func (c *Client) Write(_ context.Context, sp Space, p string, data []byte) error {
	p, err := filePath(p)
	if err != nil {
		return err
	}

	dav := c.dav(sp)

	if dir := path.Dir(p); dir != "." {
		if err := dav.MkdirAll("/"+dir, 0o755); err != nil {
			return c.explain(err, sp, dir)
		}
	}

	if err := dav.Write("/"+p, data, 0o644); err != nil {
		return c.explain(err, sp, p)
	}

	return nil
}

// dav is a WebDAV client of the space; the transport signs every request in.
func (c *Client) dav(sp Space) *gowebdav.Client {
	// gowebdav escapes the path segments of its root itself, the "!" of a mountpoint's id among them
	dav := gowebdav.NewAuthClient(c.base+"/dav/spaces/"+sp.ID, gowebdav.NewEmptyAuth())
	dav.SetTransport(c.http.Transport)
	dav.SetTimeout(c.http.Timeout)

	return dav
}

func (c *Client) spaceURL(sp Space) string {
	return c.base + "/dav/spaces/" + url.PathEscape(sp.ID)
}

func (c *Client) refused() error {
	return fail(ErrRefused, "OpenCloud refused %s", c.sentence)
}

// explain turns a WebDAV failure into a sentence a model can pass on.
func (c *Client) explain(err error, sp Space, p string) error {
	// gowebdav nests the status a level deeper when its sign-in fails, out of IsErrCode's reach
	var status gowebdav.StatusError

	errors.As(err, &status)

	switch {
	case status.Status == http.StatusNotFound:
		return fail(ErrNotFound, "%q is not in the space %s", p, sp.Name)
	case status.Status == http.StatusUnauthorized:
		return c.refused()
	case status.Status == http.StatusTooEarly:
		// OpenCloud answers 425 with no body while the file's postprocessing runs after its upload
		return fail(ErrProcessing, "OpenCloud is still processing %q in the space %s after its upload; try again in a moment", p, sp.Name)
	case errors.Is(err, ErrForeignOrigin):
		return err
	}

	return fmt.Errorf("%s in the space %s: %w", p, sp.Name, err)
}

// Clean is p as a path inside a space, without a leading slash; "" is the space's top. A path
// that leads out of the space is refused, never quietly folded back in.
func Clean(p string) (string, error) {
	p = strings.TrimSpace(p)
	if strings.ContainsRune(p, 0) {
		return "", fail(ErrOutsideSpace, "%q is not a path in the space", p)
	}

	clean := path.Clean(strings.TrimLeft(p, "/"))
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fail(ErrOutsideSpace, "%q leads outside the space", p)
	}

	if clean == "." {
		return "", nil
	}

	return clean, nil
}

func filePath(p string) (string, error) {
	clean, err := Clean(p)
	if err != nil {
		return "", err
	}

	if clean == "" {
		return "", fail(ErrNotFound, "%q is not a file path in the space", p)
	}

	return clean, nil
}
