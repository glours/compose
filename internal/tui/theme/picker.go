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

package theme

import (
	"charm.land/bubbles/v2/filepicker"
	"charm.land/lipgloss/v2"
)

// Picker returns the styles of the Bubbles file picker, from the same tokens as
// the rest of the screen. Without colour, the cues are attributes: bold
// directories, a reversed selection, faint files that cannot be chosen.
func (s Styles) Picker() filepicker.Styles {
	p := s.P
	base := lipgloss.NewStyle()
	if s.NoColor {
		faint := base.Faint(true)
		return filepicker.Styles{
			DisabledCursor:   faint,
			Cursor:           base.Bold(true),
			Symlink:          base,
			Directory:        base.Bold(true),
			File:             base,
			DisabledFile:     faint,
			Permission:       faint,
			Selected:         base.Reverse(true).Bold(true),
			DisabledSelected: faint.Reverse(true),
			FileSize:         faint,
			EmptyDirectory:   faint.PaddingLeft(2).SetString("empty directory"),
		}
	}
	return filepicker.Styles{
		DisabledCursor:   base.Foreground(p.Muted),
		Cursor:           base.Foreground(p.Accent).Bold(true),
		Symlink:          base.Foreground(p.Sub),
		Directory:        base.Foreground(p.Accent).Bold(true),
		File:             base.Foreground(p.Fg),
		DisabledFile:     base.Foreground(p.Muted),
		Permission:       base.Foreground(p.Muted),
		Selected:         base.Foreground(p.Fg).Background(p.FocusBg).Bold(true),
		DisabledSelected: base.Foreground(p.Muted).Background(p.FocusBg),
		FileSize:         base.Foreground(p.Muted),
		EmptyDirectory:   base.Foreground(p.Muted).PaddingLeft(2).SetString("empty directory"),
	}
}
