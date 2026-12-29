package opencloudtest

import (
	"context"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/net/webdav"
)

// spacesOf are the spaces user sees, its own, those it is a member of and its mountpoints, and
// the spaces of the folders shared with it, which it reaches by ids below those folders only.
func (c *Cloud) spacesOf(user string) (mine, bases []*space) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, s := range c.spaces {
		if s.owner == user || c.member(s, user) {
			mine = append(mine, s)
		}
	}

	mine = append(mine, c.mounts(user, true)...)

	for _, s := range mine {
		if s.base != nil && !slices.Contains(mine, s.base) && !slices.Contains(bases, s.base) {
			bases = append(bases, s.base)
		}
	}

	return mine, bases
}

// declined are the mountpoints user would have of the shares it declined, and the spaces they are of.
func (c *Cloud) declined(user string) (mounts, bases []*space) {
	c.mu.Lock()
	defer c.mu.Unlock()

	mounts = c.mounts(user, false)
	for _, m := range mounts {
		bases = append(bases, m.base)
	}

	return mounts, bases
}

// mounts are the mountpoints of the user, one for each file or folder others share with it that it
// accepted, as OpenCloud lists them among the drives, a name that is taken with a number behind it,
// or else those it declined; the caller holds c.mu.
func (c *Cloud) mounts(user string, accepted bool) []*space {
	var out []*space

	seen, taken := map[string]bool{}, map[string]int{}

	for _, g := range c.grants {
		if g.accepted[user] != accepted || seen[g.item] || !slices.Contains(c.reached(g), user) {
			continue
		}

		seen[g.item] = true
		sid, h, _ := strings.Cut(g.item, "!")
		dir := unhex(h)

		i := slices.IndexFunc(c.spaces, func(s *space) bool { return s.id == sid })
		if i < 0 || dir == "" || dir == "/" {
			continue
		}

		base := c.spaces[i]
		if _, err := base.fs.Stat(context.Background(), dir); err != nil {
			continue
		}

		name := path.Base(dir)
		if n := taken[name]; n > 0 {
			name = fmt.Sprintf("%s (%d)", name, n)
		}

		taken[path.Base(dir)]++

		// OpenCloud names a mountpoint <storage>$<space>!<share>, a search's hit in it <storage>!<share>
		id := "mounts$mounts!" + g.id
		sub := subFS{base.fs, dir}
		out = append(out, &space{
			owner: user, id: id, name: name, kind: "mountpoint", fs: sub, base: base, dir: dir, share: "mounts!" + g.id,
			dav: &webdav.Handler{Prefix: "/dav/spaces/" + id, FileSystem: sub, LockSystem: webdav.NewMemLS()},
		})
	}

	return out
}

// origin is the space and path the file or folder p of s is in: for a mountpoint the space of the
// shared folder and the path there.
func (s *space) origin(p string) (*space, string) {
	if s.base != nil {
		return s.base, path.Join(s.dir, p)
	}

	return s, p
}

// reaches reports whether the user of the spaces mine sees p of the space s: in a space of its own,
// or below a folder shared with it.
func reaches(mine []*space, s *space, p string) bool {
	return slices.ContainsFunc(mine, func(m *space) bool {
		return m == s || m.base == s && (p == m.dir || strings.HasPrefix(p, m.dir+"/"))
	})
}

// subFS is the folder dir of fs as a file system of its own.
type subFS struct {
	fs  webdav.FileSystem
	dir string
}

func (f subFS) Mkdir(ctx context.Context, name string, perm os.FileMode) error {
	return f.fs.Mkdir(ctx, path.Join(f.dir, name), perm)
}

func (f subFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	return f.fs.OpenFile(ctx, path.Join(f.dir, name), flag, perm)
}

func (f subFS) RemoveAll(ctx context.Context, name string) error {
	return f.fs.RemoveAll(ctx, path.Join(f.dir, name))
}

func (f subFS) Rename(ctx context.Context, oldName, newName string) error {
	return f.fs.Rename(ctx, path.Join(f.dir, oldName), path.Join(f.dir, newName))
}

func (f subFS) Stat(ctx context.Context, name string) (os.FileInfo, error) {
	return f.fs.Stat(ctx, path.Join(f.dir, name))
}

// mountpointJSON is the mountpoint as LibreGraph writes a drive: its root has no etag of its own,
// only that of the shared folder; the caller holds c.mu.
func (s *space) mountpointJSON() map[string]any {
	return map[string]any{
		"id": s.id, keyName: s.name, keyDriveType: s.kind, keyWebURL: "https://cloud.example.com/f/" + s.id,
		"root": map[string]any{"remoteItem": map[string]any{
			"id": fileID(s.base.id, s.dir), keyETag: fmt.Sprintf(`"%d"`, s.base.etag(s.dir)), keyPath: s.dir,
			keyName: path.Base(s.dir), "driveAlias": s.base.kind + "/" + strings.ToLower(s.base.name),
		}},
	}
}
