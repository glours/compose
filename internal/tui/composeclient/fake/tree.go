/*
   Copyright 2026 Docker Compose CLI authors

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/

package fake

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

// NodeKind is the kind of a node of the virtual file system.
type NodeKind int

// The kinds of node.
const (
	File NodeKind = iota
	Dir
	// Denied is a directory that cannot be read.
	Denied
	// Link is a symlink to Node.Target.
	Link
	// Dangling is a symlink to nothing.
	Dangling
)

// Node is a node of the virtual file system.
type Node struct {
	Kind   NodeKind
	Target string
}

// DefaultTree is the file system the fake browses: the shop project next to a
// few siblings, with the awkward cases (denied, huge, symlinks, several candidates).
func DefaultTree() map[string]Node {
	t := map[string]Node{"/": {Kind: Dir}}
	dirs := []string{"/src", "/src/shop", "/src/shop/src", "/src/blog", "/src/blog/.hidden", "/src/infra", "/src/legacy", "/src/empty", "/src/big"}
	for _, d := range dirs {
		t[d] = Node{Kind: Dir}
	}
	files := []string{
		"/src/shop/compose.yaml", "/src/shop/.env",
		"/src/blog/compose.yaml", "/src/blog/compose.override.yaml", "/src/blog/docker-compose.yml", "/src/blog/custom.yaml", "/src/blog/notes.txt",
		"/src/infra/compose.yaml", "/src/legacy/compose.yaml",
	}
	for _, f := range files {
		t[f] = Node{Kind: File}
	}
	for i := range 2300 {
		t[fmt.Sprintf("/src/big/svc%04d.yaml", i)] = Node{Kind: File}
	}
	t["/src/secret"] = Node{Kind: Denied}
	t["/src/link"] = Node{Kind: Link, Target: "/src/blog"}
	t["/src/dangling"] = Node{Kind: Dangling}
	return t
}

// SetTree replaces the virtual file system.
func (c *Client) SetTree(t map[string]Node) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tree = t
}

// ReadDirCalls is the number of ReadDir calls.
func (c *Client) ReadDirCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readDirCalls
}

// Opened returns the targets passed to OpenPath, in order.
func (c *Client) Opened() []cc.OpenTarget {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]cc.OpenTarget(nil), c.opened...)
}

func (c *Client) resolve(path string) (Node, bool) {
	n, ok := c.tree[path]
	for range 8 { // symlink chains
		if !ok || n.Kind != Link {
			break
		}
		n, ok = c.tree[n.Target]
	}
	return n, ok
}

// ReadDir implements ComposeClient.
func (c *Client) ReadDir(ctx context.Context, path string) ([]cc.RawEntry, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readDirCalls++
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := c.resolve(path)
	switch {
	case !ok || n.Kind == File:
		return nil, false, errors.New("no such file or directory")
	case n.Kind == Denied:
		return nil, false, fs.ErrPermission
	}
	var out []cc.RawEntry
	for p, child := range c.tree {
		if p == path || filepath.Dir(p) != path {
			continue
		}
		e := cc.RawEntry{Name: filepath.Base(p)}
		switch child.Kind {
		case Dir, Denied:
			e.IsDir = true
		case Link:
			target, ok := c.resolve(child.Target)
			e.Symlink, e.IsDir, e.Broken = true, ok && (target.Kind == Dir || target.Kind == Denied), !ok
		case Dangling:
			e.Symlink, e.Broken = true, true
		}
		out = append(out, e)
		if len(out) >= cc.MaxScan {
			return out, true, nil
		}
	}
	return out, false, nil
}

// OpenPath implements ComposeClient: the project is named after its directory.
func (c *Client) OpenPath(ctx context.Context, t cc.OpenTarget) (cc.Project, error) {
	raw, trunc, err := c.ReadDir(ctx, t.Dir)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.opened = append(c.opened, t)
	files, dir := t.Files, t.Dir
	if len(files) == 0 {
		if err != nil {
			return cc.Project{}, err
		}
		if files = cc.BuildDir(dir, raw, true, trunc).Project; len(files) == 0 {
			return cc.Project{}, fmt.Errorf("no compose file in %s", dir)
		}
	} else {
		dir = filepath.Dir(files[0])
	}
	if dir == c.project.WorkingDir {
		return c.project, nil
	}
	return cc.Project{
		Name: filepath.Base(dir), ConfigFiles: files, WorkingDir: dir,
		Services: []cc.ServiceSpec{{Name: "web", Replicas: 1}},
	}, nil
}
