package tui

import (
	"fmt"
	"strings"
)

type itemKind int

const (
	kindCheck itemKind = iota
	kindRadio
	kindAction
	kindHeader
	kindInfo
)

type item struct {
	kind  itemKind
	id    string
	label string
	desc  string
	group string
	on    bool
}

// menu is a vertical list where Enter activates the highlighted row.
// Checkbox and radio rows toggle in place; action rows (always last) navigate.
type menu struct {
	title  string
	intro  []string
	items  []item
	cursor int
}

func newMenu(title string, intro ...string) *menu {
	return &menu{title: title, intro: intro}
}

func (m *menu) header(label string) *menu {
	m.items = append(m.items, item{kind: kindHeader, label: label})
	return m
}

func (m *menu) info(label string) *menu {
	m.items = append(m.items, item{kind: kindInfo, label: label})
	return m
}

func (m *menu) check(group, id, label, desc string, on bool) *menu {
	m.items = append(m.items, item{kind: kindCheck, group: group, id: id, label: label, desc: desc, on: on})
	return m
}

func (m *menu) radio(group, id, label, desc string, on bool) *menu {
	m.items = append(m.items, item{kind: kindRadio, group: group, id: id, label: label, desc: desc, on: on})
	return m
}

func (m *menu) action(id, label, desc string) *menu {
	m.items = append(m.items, item{kind: kindAction, id: id, label: label, desc: desc})
	return m
}

func (m *menu) selectable(i int) bool {
	return i >= 0 && i < len(m.items) && m.items[i].kind != kindHeader && m.items[i].kind != kindInfo
}

// start places the cursor on the first selectable row.
func (m *menu) start() *menu {
	m.cursor = 0
	for i := range m.items {
		if m.selectable(i) {
			m.cursor = i
			break
		}
	}
	return m
}

func (m *menu) move(delta int) {
	for i := m.cursor + delta; i >= 0 && i < len(m.items); i += delta {
		if m.selectable(i) {
			m.cursor = i
			return
		}
	}
}

func (m *menu) current() (item, bool) {
	if !m.selectable(m.cursor) {
		return item{}, false
	}
	return m.items[m.cursor], true
}

// activate handles Enter. It returns the action id when an action row was chosen.
func (m *menu) activate() (string, bool) {
	it, ok := m.current()
	if !ok {
		return "", false
	}
	switch it.kind {
	case kindCheck:
		m.items[m.cursor].on = !it.on
	case kindRadio:
		for i := range m.items {
			if m.items[i].kind == kindRadio && m.items[i].group == it.group {
				m.items[i].on = i == m.cursor
			}
		}
	case kindAction:
		return it.id, true
	}
	return "", false
}

// checked returns ids of ticked checkbox rows in a group.
func (m *menu) checked(group string) []string {
	var ids []string
	for _, it := range m.items {
		if it.kind == kindCheck && it.group == group && it.on {
			ids = append(ids, it.id)
		}
	}
	return ids
}

// chosen returns the id of the selected radio row in a group.
func (m *menu) chosen(group string) string {
	for _, it := range m.items {
		if it.kind == kindRadio && it.group == group && it.on {
			return it.id
		}
	}
	return ""
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func (m *menu) render(b *strings.Builder) {
	b.WriteString(m.title + "\n")
	for _, l := range m.intro {
		b.WriteString(l + "\n")
	}
	b.WriteString("\n")
	actionStarted := false
	for i, it := range m.items {
		if it.kind == kindAction && !actionStarted {
			actionStarted = true
			b.WriteString("\n")
		}
		pointer := "  "
		if i == m.cursor && m.selectable(i) {
			pointer = "> "
		}
		switch it.kind {
		case kindHeader:
			fmt.Fprintf(b, "\n  %s\n", it.label)
		case kindInfo:
			fmt.Fprintf(b, "  %s\n", it.label)
		case kindCheck:
			mark := "[ ]"
			if it.on {
				mark = "[x]"
			}
			fmt.Fprintf(b, "%s%s %s\n", pointer, mark, joinDesc(it.label, it.desc, 22))
		case kindRadio:
			mark := "( )"
			if it.on {
				mark = "(*)"
			}
			fmt.Fprintf(b, "%s%s %s\n", pointer, mark, joinDesc(it.label, it.desc, 22))
		case kindAction:
			fmt.Fprintf(b, "%s%s\n", pointer, joinDesc(it.label, it.desc, 28))
		}
	}
}

func joinDesc(label, desc string, pad int) string {
	if desc == "" {
		return label
	}
	return fmt.Sprintf("%-*s %s", pad, label, truncate(desc, 54))
}
