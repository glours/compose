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

import "slices"

// marked are the services marked for the next action, in the order of the table.
func (m Model) marked() []string {
	if len(m.marks) == 0 {
		return nil
	}
	var out []string
	for _, r := range m.serviceRows() {
		if m.marks[r.Name] {
			out = append(out, r.Name)
		}
	}
	return out
}

// actionTargets are the services an action applies to: the marked ones, else the one under the cursor.
func (m Model) actionTargets() []string {
	if marked := m.marked(); len(marked) > 0 {
		return marked
	}
	if r, ok := m.selectedService(); ok {
		return []string{r.Name}
	}
	return nil
}

// toggleMark marks or unmarks a service.
func (m Model) toggleMark(name string) Model {
	marks := make(map[string]bool, len(m.marks)+1)
	for k, v := range m.marks {
		marks[k] = v
	}
	if marks[name] {
		delete(marks, name)
	} else {
		marks[name] = true
	}
	m.marks = marks
	return m
}

// markDigit marks the Nth row on screen (1–9), so that a few services are marked in a few keys.
func (m Model) markDigit(n int) Model {
	rows := m.serviceRows()
	i := m.svcCur.Offset + n - 1
	if n < 1 || i >= len(rows) {
		return m
	}
	return m.toggleMark(rows[i].Name)
}

// markAll marks every service, or none when all are marked already.
func (m Model) markAll() Model {
	rows := m.serviceRows()
	if len(m.marked()) == len(rows) {
		m.marks = nil
		return m
	}
	marks := make(map[string]bool, len(rows))
	for _, r := range rows {
		marks[r.Name] = true
	}
	m.marks = marks
	return m
}

// withoutMarks forgets the marks of services that are not there any more.
func (m Model) pruneMarks() Model {
	if len(m.marks) == 0 {
		return m
	}
	names := m.serviceNames()
	for k := range m.marks {
		if !slices.Contains(names, k) {
			marks := make(map[string]bool, len(m.marks))
			for k2, v := range m.marks {
				if slices.Contains(names, k2) {
					marks[k2] = v
				}
			}
			m.marks = marks
			break
		}
	}
	return m
}
