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

package ui

import (
	"regexp"
	"strings"
)

// errKind is what went wrong in an operation, as far as its message says (gap G23: the SDK errors are plain strings).
type errKind int

const (
	errGeneric errKind = iota
	errMissingImage
	errAuth
	errRegistry
	errPort
	errBuild
	errDisk
)

var (
	portRe     = regexp.MustCompile(`(?:Bind for [^ ]*:|port )(\d{2,5})\b`)
	refRe      = regexp.MustCompile(`(?:reference|manifest for|repository|image) "?([\w./:@-]+)"?`)
	registryRe = regexp.MustCompile(`https?://([\w.:-]+?)/`)
)

// classifyOpError reads an operation's error: its kind, and what to do about it. The messages it knows
// are real ones, kept in testdata/errors.
func classifyOpError(msg string) (errKind, string) {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "cannot connect to the docker daemon"), strings.Contains(low, "docker.sock"):
		return errGeneric, "the Docker engine is not reachable"
	case strings.Contains(low, "port is already allocated"), strings.Contains(low, "address already in use"), strings.Contains(low, "ports are not available"):
		hint := "a published port is already in use on this machine: stop what uses it or change ports:"
		if m := portRe.FindStringSubmatch(msg); m != nil {
			hint = "port " + m[1] + " is already in use on this machine: stop what uses it or change ports:"
		}
		return errPort, hint
	case strings.Contains(low, "no space left on device"):
		return errDisk, "the disk is full: docker system df, then prune what you can"
	case strings.Contains(low, "failed to solve"), strings.Contains(low, "failed to build"), strings.Contains(low, "executor failed"):
		return errBuild, "the build failed: its last lines are in the activity"
	case strings.Contains(low, "manifest unknown"), strings.Contains(low, "not found: manifest"), strings.Contains(low, "repository does not exist"):
		hint := "the image does not exist: check its name and tag, or add a build: section"
		if m := refRe.FindStringSubmatch(msg); m != nil {
			hint = "image " + m[1] + " does not exist: check its name and tag, or add a build: section"
		}
		return errMissingImage, hint
	case strings.Contains(low, "unauthorized"), strings.Contains(low, "authentication required"), strings.Contains(low, "error from registry: denied"),
		strings.Contains(low, "requested access to the resource is denied"):
		return errAuth, "the registry refuses access: docker login " + registryHost(msg)
	case strings.Contains(low, "connection refused"), strings.Contains(low, "no such host"), strings.Contains(low, "i/o timeout"), strings.Contains(low, "tls:"):
		return errRegistry, "cannot reach the registry " + registryHost(msg) + ": is it up, and is the name right?"
	}
	return errGeneric, ""
}

func registryHost(msg string) string {
	if m := registryRe.FindStringSubmatch(msg); m != nil {
		return m[1]
	}
	return "<registry>"
}
