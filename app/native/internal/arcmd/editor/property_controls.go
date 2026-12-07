package editor

import (
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/i18n"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/wiki"
	"github.com/egoist/mygo/ui"
	"go.yaml.in/yaml/v3"
)

func propertyTypeNames() []struct{ id, name string } {
	return []struct{ id, name string }{
		{"text", i18n.T("文本")}, {"list", i18n.T("列表")}, {"number", i18n.T("数字")},
		{"checkbox", i18n.T("复选框")}, {"date", i18n.T("日期")}, {"datetime", i18n.T("日期时间")}, {"tags", i18n.T("标签")},
	}
}

// propertyType honors explicit space choices; inference never rewrites the file.
func (e *Editor) propertyType(p property) string {
	for _, types := range []map[string]string{e.propertyTypes, e.propsEdit.types} {
		switch kind := types[p.key]; kind {
		case "text", "list", "number", "checkbox", "date", "datetime", "tags":
			return kind
		}
	}
	if kind := e.propsEdit.inferred[p.key]; kind != "" {
		return kind
	}
	return e.inferPropertyType(p)
}

func (e *Editor) inferPropertyType(p property) string {
	if strings.EqualFold(p.key, "tags") || strings.EqualFold(p.key, "tag") {
		return "tags"
	}
	if p.list || p.key == "aliases" || p.key == "cssclasses" {
		return "list"
	}
	lines := strings.Split(e.Doc.Frontmatter, "\n")
	if p.start >= len(lines) {
		return "text"
	}
	_, raw, _ := strings.Cut(lines[p.start], ":")
	var node yaml.Node
	if yaml.Unmarshal([]byte(strings.TrimSpace(raw)), &node) == nil && len(node.Content) == 1 {
		n := node.Content[0]
		if n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) == 0 {
			switch n.Tag {
			case "!!bool":
				return "checkbox"
			case "!!int", "!!float":
				return "number"
			}
		}
	}
	if len(p.values) > 0 {
		if _, layout, ok := parsePropertyDate(p.values[0]); ok {
			if layout == time.DateOnly {
				return "date"
			}
			return "datetime"
		}
	}
	return "text"
}

func (e *Editor) propertyTypeControl(c *ui.Context, p property, editable bool) {
	name := i18n.T("文本")
	current := e.propertyType(p)
	for _, kind := range propertyTypeNames() {
		if current == kind.id {
			name = kind.name
		}
	}
	icon := iconParagraph
	switch current {
	case "list":
		icon = iconList
	case "number":
		icon = propertyNumberIcon
	case "checkbox":
		icon = iconCheck
	case "date", "datetime":
		icon = propertyCalendarIcon
	case "tags":
		icon = propertyTagIcon
	}
	button := ui.ButtonBase(c.Key("property-type")).Size(28, 28).Radius(8).Center().Shrink(0).
		Label(i18n.T("属性类型") + " " + p.key + " · " + name).Tooltip(i18n.T("更改属性类型") + " · " + name).Disabled(!editable)
	button.Children(func() { ui.Icon(c, icon).FontSize(14).TextColor(c.Theme().TextMuted).Label(name) })
	button.PopoverMenuButton(func(m *ui.Menu) { e.propertyTypeMenu(m, p) })
}

var propertyCalendarIcon = lucide(`<path d="M8 2v4M16 2v4M3 10h18"/><rect x="3" y="4" width="18" height="18" rx="2"/>`)
var propertyNumberIcon = lucide(`<path d="M4 9h16M4 15h16M10 3 8 21M16 3l-2 18"/>`)
var propertyTagIcon = lucide(`<path d="M20 13 13 20a2 2 0 0 1-3 0L2 12V2h10l8 8a2 2 0 0 1 0 3Z"/><circle cx="7" cy="7" r="1"/>`)

func (e *Editor) propertyTypeMenu(m *ui.Menu, p property) {
	for _, kind := range propertyTypeNames() {
		// Like Obsidian, tags have one interoperable YAML key (plus its legacy
		// alias); arbitrary multiple-value fields use the ordinary list type.
		allowed := kind.id != "tags" || strings.EqualFold(p.key, "tags") || strings.EqualFold(p.key, "tag")
		if m.Item(kind.name).Disabled(!allowed).Checked(e.propertyType(p) == kind.id).Chosen() {
			if e.ReadOnly || p.fixed {
				return
			}
			// A schema change is deliberate, but never merges or discards list items.
			if p.list && kind.id != "list" && kind.id != "tags" && len(p.values) > 1 {
				e.propsEdit.err = i18n.T("列表含多个值，请先整理内容再更改类型")
				return
			}
			if e.setPropertyType != nil {
				if err := e.setPropertyType(p.key, kind.id); err != nil {
					e.propsEdit.err = err.Error()
					return
				}
			}
			e.propsState().types[p.key] = kind.id
			e.propsEdit.popup, e.propsEdit.err = "", ""
		}
	}
}

// validatePropertyValue keeps a bad draft out of undo history and persisted YAML.
func validatePropertyValue(kind, value string) string {
	if value == "" {
		return ""
	}
	switch kind {
	case "number":
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return i18n.T("请输入有效数字")
		}
	case "checkbox":
		if !strings.EqualFold(value, "true") && !strings.EqualFold(value, "false") {
			return i18n.T("请输入 true 或 false")
		}
	case "date", "datetime":
		_, layout, ok := parsePropertyDate(value)
		if !ok || kind == "date" && layout != time.DateOnly || kind == "datetime" && layout == time.DateOnly {
			return i18n.T("请输入有效日期或日期时间")
		}
	}
	return ""
}

func (e *Editor) commitPropertyValue(i int, p property, value string) {
	if e.ReadOnly || p.fixed {
		return
	}
	kind := e.propertyType(p)
	if kind != "text" {
		value = strings.TrimSpace(value)
	}
	if err := validatePropertyValue(kind, value); err != "" {
		e.propsEdit.err = p.key + ": " + err
		return
	}
	if kind == "checkbox" {
		value = strings.ToLower(value)
	}
	// Quote text that YAML would otherwise read as a bool, number or timestamp.
	if kind == "text" && value != "" {
		var node yaml.Node
		if yaml.Unmarshal([]byte(value), &node) == nil && len(node.Content) == 1 && node.Content[0].Tag != "!!str" {
			e.setProperties(spliceLines(e.Doc.Frontmatter, p.start, p.end, []string{formatYAMLScalar(p.key) + ": " + strconv.Quote(value)}))
			return
		}
	}
	e.setProperty(i, []string{value}, false)
}

func (e *Editor) propertyTextField(c *ui.Context, i int, p property, value string) {
	e.propsField(c, "value:"+p.key, value, p.key, func(v string) { e.commitPropertyValue(i, p, v) }).Placeholder(i18n.T("空"))
	if err := validatePropertyValue(e.propertyType(p), value); err != "" {
		ui.Icon(c, iconWarn).FontSize(14).TextColor(c.Theme().Danger).Tooltip(err).Label(err)
	}
	e.propertyLinkButton(c, value)
}

func (e *Editor) propertyLinkButton(c *ui.Context, value string) {
	var open func()
	links := wiki.Links(value)
	if len(links) == 1 && strings.HasPrefix(value, "[[") && strings.HasSuffix(value, "]]") && e.openWiki != nil {
		open = func() { e.openWiki(links[0].Target) }
	} else if u, err := url.Parse(value); err == nil && (u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "mailto") && e.openLink != nil {
		open = func() { e.openLink(value) }
	}
	if open != nil {
		b := ui.ButtonBase(c.Key("open-property-link:"+value)).Size(24, 24).Center().Radius(8).Label(i18n.T("打开链接") + " " + value).Tooltip(i18n.T("打开链接"))
		b.Children(func() { ui.Icon(c, iconLink).FontSize(14) })
		if b.Clicked() {
			open()
		}
	}
}

func parsePropertyDate(value string) (time.Time, string, bool) {
	for _, layout := range []string{time.DateOnly, time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if tm, err := time.Parse(layout, value); err == nil {
			return tm, layout, true
		}
	}
	return time.Time{}, "", false
}

func (e *Editor) propertyDate(c *ui.Context, i int, p property, value string) {
	ps := e.propsState()
	id := "date:" + p.key
	b := ui.ButtonBase(c.Key("date-value")).MinHeight(propsRowH).Grow(1).MinWidth(0).Padding(4, 8).Radius(8).AlignItems(ui.Center).Justify(ui.Start).Label(p.key).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(e.page.Hover)
	}
	b.Children(func() {
		label, ink := value, c.Theme().Text
		if _, _, valid := parsePropertyDate(value); valid {
			label = strings.Replace(value, "T", " ", 1)
		}
		if label == "" {
			label, ink = i18n.T("空"), c.Theme().TextMuted
		}
		ui.Text(c, label).FontSize(13).TextColor(ink).SingleLine().MinWidth(0).Shrink(1)
	})
	if b.Clicked() {
		ps.popup = id
		ps.query = value
		var ok bool
		ps.date, ps.dateLayout, ok = parsePropertyDate(value)
		if !ok {
			ps.date = c.Now()
			ps.dateLayout = time.DateOnly
		}
		if e.propertyType(p) == "date" {
			ps.dateLayout = time.DateOnly
		}
		if e.propertyType(p) == "datetime" && ps.dateLayout == time.DateOnly {
			ps.dateLayout = "2006-01-02T15:04:05"
		}
	}
	open := ps.popup == id
	ui.PopoverBase(c.Key("property-calendar"), b, &open, func(panel ui.Element) {
		propertyPopover(c, panel)
		ui.Column(c).Gap(12).Children(func() {
			input := ui.TextInput(c.Key("date-text"), &ps.query).Label(i18n.T("日期值")).Placeholder("YYYY-MM-DD").FontSize(13)
			if input.Submitted() {
				if err := validatePropertyValue(e.propertyType(p), ps.query); err != "" {
					ps.err = err
				} else {
					e.commitPropertyValue(i, p, ps.query)
					open = false
				}
			}
			if ui.Calendar(c.Key("calendar"), &ps.date).Browse().AutoFocus().AlignSelf(ui.Center).Changed() {
				e.commitPropertyValue(i, p, ps.date.Format(ps.dateLayout))
				ps.query = ps.date.Format(ps.dateLayout)
				if e.propertyType(p) == "date" {
					open = false
				}
			}
			if e.propertyType(p) == "datetime" {
				if ui.TimeInput(c.Key("time"), &ps.date).Label(i18n.T("时间")).Changed() {
					e.commitPropertyValue(i, p, ps.date.Format(ps.dateLayout))
					ps.query = ps.date.Format(ps.dateLayout)
				}
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, i18n.T("今天")).Clicked() {
					now := c.Now()
					ps.date = time.Date(now.Year(), now.Month(), now.Day(), ps.date.Hour(), ps.date.Minute(), ps.date.Second(), ps.date.Nanosecond(), ps.date.Location())
					e.commitPropertyValue(i, p, ps.date.Format(ps.dateLayout))
					open = false
				}
				if ui.Button(c, i18n.T("清空")).Clicked() {
					kind := e.propertyType(p)
					if e.setPropertyType != nil {
						if err := e.setPropertyType(p.key, kind); err != nil {
							ps.err = err.Error()
							return
						}
					}
					ps.types[p.key] = kind
					e.setProperty(i, nil, false)
					open = false
				}
				ui.Spacer(c)
				if ui.PrimaryButton(c, i18n.T("完成")).Clicked() {
					open = false
				}
			})
		})
	})
	if !open && ps.popup == id {
		ps.popup = ""
	}
}

func (e *Editor) propertyListPicker(c *ui.Context, anchor ui.Element, i int, p property) {
	if e.propertyType(p) != "tags" || e.propertyTags == nil {
		return
	}
	ps := e.propsState()
	id := "select:" + p.key
	open := ps.popup == id
	ui.PopoverBase(c.Key("property-tags"), anchor, &open, func(panel ui.Element) {
		propertyPopover(c, panel)
		ui.Column(c).Gap(8).Children(func() {
			input := ui.TextInput(c.Key("filter"), &ps.query).Placeholder(i18n.T("搜索或新增标签")).Label(i18n.T("搜索或新增标签")).AutoFocus()
			query := strings.TrimPrefix(strings.TrimSpace(ps.query), "#")
			all := e.propertyTags()
			all = append(slices.Clone(all), p.values...)
			if input.Submitted() && wiki.ValidTag(query) {
				for _, tag := range all {
					if strings.EqualFold(query, tag) {
						query = tag
						break
					}
				}
				if !slices.ContainsFunc(p.values, func(v string) bool { return strings.EqualFold(v, query) }) {
					e.setProperty(i, append(slices.Clone(p.values), query), true)
				}
				ps.query = ""
				return
			}
			seen := map[string]bool{}
			ui.Scroll(c.Key("choices")).MaxHeight(240).Shrink(1).Children(func() {
				for _, tag := range all {
					key := strings.ToLower(tag)
					if seen[key] {
						continue
					}
					seen[key] = true
					if !strings.Contains(key, strings.ToLower(query)) {
						continue
					}
					on := slices.ContainsFunc(p.values, func(v string) bool { return strings.EqualFold(v, tag) })
					if ui.Checkbox(c.Key(tag), &on, tag).Label(tag).MinHeight(32).PaddingX(4).Changed() {
						values := slices.DeleteFunc(slices.Clone(p.values), func(v string) bool { return strings.EqualFold(v, tag) })
						if on {
							values = append(values, tag)
						}
						e.setProperty(i, values, true)
						return
					}
				}
			})
			if query != "" && !seen[strings.ToLower(query)] {
				if ui.Button(c, fmt.Sprintf(i18n.T("添加标签 %s"), query)).Disabled(!wiki.ValidTag(query)).Clicked() {
					e.setProperty(i, append(slices.Clone(p.values), query), true)
					ps.query = ""
				}
			} else if len(all) == 0 {
				ui.Text(c, i18n.T("空间内暂无标签")).FontSize(13).TextColor(c.Theme().TextMuted)
			}
		})
	})
	if !open && ps.popup == id {
		ps.popup = ""
	}
}

// A list chip edits in place through a small popover, so commas remain part of
// that item instead of silently splitting its value.
func (e *Editor) propertyListEditor(c *ui.Context, anchor ui.Element, i int, p property, item int) {
	ps := e.propsState()
	id := fmt.Sprintf("item:%s:%d", p.key, item)
	open := ps.popup == id
	ui.PopoverBase(c.Key("edit-item"), anchor, &open, func(panel ui.Element) {
		propertyPopover(c, panel)
		ui.Column(c).Gap(8).Children(func() {
			input := ui.TextInput(c, &ps.query).Label(i18n.T("列表值")).AutoFocus()
			submitted := input.Submitted()
			doneClicked := false
			ui.Row(c).Justify(ui.End).Children(func() {
				doneClicked = ui.PrimaryButton(c, i18n.T("完成")).Clicked()
			})
			if submitted || doneClicked {
				values := slices.Clone(p.values)
				values[item] = ps.query
				e.setProperty(i, values, true)
				open = false
			}
		})
	})
	if !open && ps.popup == id {
		ps.popup = ""
	}
}

// Property panels size to their content, not the full-width field anchor.
func propertyPopover(c *ui.Context, panel ui.Element) {
	t := c.Theme()
	w, _ := c.Size()
	panel.Width(min(272, w-32)).MinWidth(0).Padding(12).Margin(4, 0, 0, 0).
		Background(t.Surface).Border(1, t.Border).Radius(16).
		Shadow(0, 8, 24, 0, floatShadow(t.Dark)).Label(i18n.T("属性编辑"))
}
