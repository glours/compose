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

package tui

import "charm.land/bubbles/v2/key"

type keymap struct {
	Up, Down, Top, Bottom  key.Binding
	Mark, Enter, Back      key.Binding
	Follow                 key.Binding
	Restart                key.Binding
	Stop, Start, StopOnly  key.Binding
	Palette, PaletteFilter key.Binding
	PaletteRun             key.Binding
	PaletteClose           key.Binding
	Retry                  key.Binding
	Quit                   key.Binding
	UpAll, DownAll         key.Binding
	Confirm, Cancel        key.Binding
	Volumes, Images        key.Binding
	Orphans                key.Binding
	Problem                key.Binding
	TabNext, TabPrev       key.Binding
	LogsTab                key.Binding
	Watch                  key.Binding
	Projects, Help         key.Binding
	Browse, Refresh        key.Binding
	Select                 key.Binding
	ParentDir, HomeDir     key.Binding
	GoTo, Places, PathGo   key.Binding
	OpenDir, Hidden        key.Binding
}

func newKeymap(ascii bool) keymap {
	space, enter, ell := "␣", "⏎", "…"
	if ascii {
		space, enter, ell = "spc", "ret", "~"
	}
	return keymap{
		Up:            key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("jk", "move")),
		Down:          key.NewBinding(key.WithKeys("j", "down")),
		Top:           key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g/G", "top/bottom")),
		Bottom:        key.NewBinding(key.WithKeys("G", "end")),
		Mark:          key.NewBinding(key.WithKeys("space"), key.WithHelp(space, "mark")),
		Enter:         key.NewBinding(key.WithKeys("enter"), key.WithHelp(enter, "logs")),
		Back:          key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Follow:        key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "follow")),
		Restart:       key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restart")),
		Palette:       key.NewBinding(key.WithKeys(":"), key.WithHelp(":", "cmds")),
		PaletteFilter: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		PaletteClose:  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close")),
		PaletteRun:    key.NewBinding(key.WithKeys("enter"), key.WithHelp(enter, "run")),
		Stop:          key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "stop")),
		Start:         key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "start")),
		StopOnly:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "stop only")),
		Retry:         key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "retry")),
		Quit:          key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		UpAll:         key.NewBinding(key.WithKeys("U"), key.WithHelp("U", "up")),
		DownAll:       key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "down")),
		Confirm:       key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "confirm")),
		Cancel:        key.NewBinding(key.WithKeys("esc", "n"), key.WithHelp("esc", "cancel")),
		Volumes:       key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "volumes")),
		Images:        key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "images")),
		Problem:       key.NewBinding(key.WithKeys("!"), key.WithHelp("!", "issue")),
		TabNext:       key.NewBinding(key.WithKeys("]"), key.WithHelp("[ ]", "tabs")),
		TabPrev:       key.NewBinding(key.WithKeys("[")),
		Projects:      key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "projects")),
		Help:          key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Browse:        key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open file"+ell)),
		Select:        key.NewBinding(key.WithKeys("enter"), key.WithHelp(enter, "open")),
		Refresh:       key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		ParentDir:     key.NewBinding(key.WithKeys("backspace", "h", "left"), key.WithHelp("bksp", "parent")),
		HomeDir:       key.NewBinding(key.WithKeys("~"), key.WithHelp("~", "home")),
		GoTo:          key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "path")),
		Places:        key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "places")),
		OpenDir:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open dir")),
		Hidden:        key.NewBinding(key.WithKeys("."), key.WithHelp(".", "hidden")),
		PathGo:        key.NewBinding(key.WithKeys("enter"), key.WithHelp(enter, "go")),
		Watch:         key.NewBinding(key.WithKeys("W"), key.WithHelp("W", "watch")),
		LogsTab:       key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "logs")),
		Orphans:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "orphans")),
	}
}
