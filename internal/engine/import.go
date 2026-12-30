// SPDX-License-Identifier: MPL-2.0
package engine

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	todo "folio/internal/todotxt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

type Preview struct {
	Name      string
	Changes   []Change
	Blobs     map[string]json.RawMessage
	Duplicate int
	Tasks     int
	Lists     int
	Skipped   int
	Original  []byte
}

func (s *Store) Plan(path string) (*Preview, error) {
	b, e := readLimited(path, 150<<20)
	if e != nil {
		return nil, e
	}
	return s.PlanBytes(filepath.Base(path), b)
}
func (s *Store) PlanBytes(filename string, b []byte) (*Preview, error) {
	p := &Preview{Name: filepath.Base(filename), Original: b}
	if len(b) == 0 {
		return nil, errors.New("空文件")
	}
	if len(b) > 150<<20 {
		return nil, errors.New("导入文件超过 150 MiB")
	}
	seen := map[string]bool{}
	for _, v := range s.Heads() {
		seen[v.ID] = true
	}
	add := func(r Record) {
		if seen[r.ID] {
			p.Duplicate++
			return
		}
		seen[r.ID] = true
		if r.Kind == "list" {
			p.Lists++
		} else {
			p.Tasks++
		}
		p.Changes = append(p.Changes, Change{Data: r})
	}
	lists := map[string]string{}
	list := func(id, title string) string {
		if title == "" {
			title = "导入任务"
		}
		if id == "" {
			id = Stable("list-name", title)
		}
		if v, ok := lists[id]; ok {
			return v
		}
		lists[id] = id
		add(Record{ID: id, Title: title, Kind: "list"})
		return id
	}
	bb, e := utf8bytes(b)
	if e != nil {
		return nil, e
	}
	ext := strings.ToLower(filepath.Ext(filename))
	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	switch ext {
	case ".json":
		var meta struct {
			Format string            `json:"format"`
			Lists  []json.RawMessage `json:"lists"`
		}
		if e = json.Unmarshal(bb, &meta); e != nil {
			return nil, e
		}
		if meta.Format == "folio-archive/1" {
			var bk Backup
			if e = json.Unmarshal(bb, &bk); e != nil {
				return nil, e
			}
			if bk.Data == nil {
				return nil, errors.New("备份缺少事件")
			}
			p.Blobs = map[string]json.RawMessage{}
			old := map[string]bool{}
			for _, h := range s.Hashes() {
				old[h] = true
			}
			for h, blob := range bk.Data {
				if _, e = parse(h, blob); e != nil {
					return nil, e
				}
				if old[h] {
					p.Duplicate++
				} else {
					p.Blobs[h] = blob
				}
			}
			return p, nil
		}
		if meta.Format != "folio-ms-todo/1" && meta.Lists == nil {
			return nil, errors.New("仅支持本软件备份或 Microsoft 导出助手的 JSON（须含 lists，不是裸 Graph 分页）")
		}
		for _, l := range meta.Lists {
			var v struct {
				ID, DisplayName string
				Tasks           []json.RawMessage
			}
			if e = json.Unmarshal(l, &v); e != nil {
				return nil, e
			}
			if v.ID == "" || v.DisplayName == "" {
				return nil, errors.New("Graph 列表缺少 id 或 displayName")
			}
			lid := list(Stable("ms-list", v.ID), v.DisplayName)
			for _, t := range v.Tasks {
				var q struct {
					ID, Title, Status, Importance, CreatedDateTime   string
					Body                                             struct{ Content, ContentType string }
					DueDateTime, CompletedDateTime, ReminderDateTime struct{ DateTime, TimeZone string }
					IsReminderOn                                     bool
					Categories                                       []string
					ChecklistItems                                   []struct {
						DisplayName string
						IsChecked   bool
					}
				}
				if e = json.Unmarshal(t, &q); e != nil {
					return nil, e
				}
				if q.ID == "" || strings.TrimSpace(q.Title) == "" {
					return nil, errors.New("Graph 任务缺少 id 或标题")
				}
				r := Record{ID: Stable("ms-task", v.ID, q.ID), List: lid, Kind: "task", Title: q.Title, Done: q.Status == "completed", Priority: q.Importance, Notes: q.Body.Content, Tags: q.Categories, Due: dateTZ(q.DueDateTime.DateTime, q.DueDateTime.TimeZone), Completed: dateTZ(q.CompletedDateTime.DateTime, q.CompletedDateTime.TimeZone), Created: q.CreatedDateTime, Source: t}
				if q.IsReminderOn {
					r.Reminder = dateTZ(q.ReminderDateTime.DateTime, q.ReminderDateTime.TimeZone)
				}
				for _, step := range q.ChecklistItems {
					r.Steps = append(r.Steps, Step{step.DisplayName, step.IsChecked})
				}
				add(r)
			}
		}
	case ".tdl", ".xml":
		d := xml.NewDecoder(bytes.NewReader(bb))
		d.CharsetReader = func(cs string, r io.Reader) (io.Reader, error) {
			if strings.Contains(strings.ToLower(cs), "utf-16") || strings.EqualFold(cs, "utf-8") {
				return r, nil
			}
			return nil, fmt.Errorf("未支持 XML 编码 %s", cs)
		}
		var lid string
		parents := []string{}
		indices := []int{}
		seq := 0
		for {
			tok, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			switch v := tok.(type) {
			case xml.StartElement:
				a := map[string]string{}
				for _, attr := range v.Attr {
					a[strings.ToUpper(attr.Name.Local)] = attr.Value
				}
				switch strings.ToUpper(v.Name.Local) {
				case "TODOLIST":
					if lid != "" {
						return nil, errors.New("TDL 结构不正确")
					}
					lid = list("", first(a["PROJECTNAME"], base))
				case "TASK":
					if lid == "" {
						return nil, errors.New("没有 TODOLIST 根节点")
					}
					seq++
					if a["TITLE"] == "" {
						return nil, fmt.Errorf("任务 %d 缺标题", seq)
					}
					id := a["ID"]
					if id == "" {
						id = fmt.Sprintf("row:%d", seq)
					}
					r := Record{Kind: "task", List: lid, ID: Stable("tdl", lid, id), Title: a["TITLE"], Created: first(a["CREATIONDATESTRING"], a["CREATIONDATE"]), Due: first(a["DUEDATESTRING"], a["DUEDATE"]), Completed: first(a["DONEDATESTRING"], a["DONEDATE"]), Priority: a["PRIORITY"], Notes: a["COMMENTS"]}
					r.Done = r.Completed != "" || a["PERCENTDONE"] == "100"
					if len(parents) > 0 {
						r.Tags = append(r.Tags, "父任务："+parents[len(parents)-1])
					}
					r.Source, _ = json.Marshal(a)
					n := len(p.Changes)
					add(r)
					if len(p.Changes) == n {
						n = -1
					}
					indices = append(indices, n)
					parents = append(parents, r.Title)
				case "COMMENTS":
					if len(indices) > 0 {
						var note string
						if e = d.DecodeElement(&note, &v); e != nil {
							return nil, e
						}
						j := indices[len(indices)-1]
						if j >= 0 && note != "" {
							p.Changes[j].Data.Notes = note
						}
					}
				}
			case xml.EndElement:
				if strings.EqualFold(v.Name.Local, "TASK") && len(parents) > 0 {
					parents = parents[:len(parents)-1]
					indices = indices[:len(indices)-1]
				}
			}
		}
		if lid == "" {
			return nil, errors.New("不是 AbstractSpoon ToDoList XML")
		}
	case ".txt":
		occurrences := map[string]int{}
		for _, line := range strings.Split(string(bb), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			t, err := todo.ParseTask(line)
			if err != nil {
				return nil, fmt.Errorf("todo.txt：%w", err)
			}
			listName := base
			if len(t.Projects) > 0 {
				listName = t.Projects[0]
			}
			lid := list("", listName)
			occurrences[line]++
			due, done, created := "", "", ""
			if !t.DueDate.IsZero() {
				due = t.DueDate.Format(time.DateOnly)
			}
			if !t.CompletedDate.IsZero() {
				done = t.CompletedDate.Format(time.DateOnly)
			}
			if !t.CreatedDate.IsZero() {
				created = t.CreatedDate.Format(time.DateOnly)
			}
			raw, _ := json.Marshal(line)
			r := Record{ID: Stable("txt", lid, line, fmt.Sprint(occurrences[line])), Kind: "task", List: lid, Title: first(t.Todo, line), Priority: t.Priority, Done: t.Completed, Due: due, Completed: done, Created: created, Tags: append(t.Contexts, t.Projects...), Source: raw}
			add(r)
		}
	case ".csv":
		rows, err := csv.NewReader(bytes.NewReader(bb)).ReadAll()
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, errors.New("空 CSV")
		}
		cols := map[string]int{}
		for i, k := range rows[0] {
			cols[strings.ToLower(strings.TrimSpace(k))] = i
		}
		get := func(row []string, keys ...string) string {
			for _, k := range keys {
				if i, ok := cols[k]; ok && i < len(row) {
					return row[i]
				}
			}
			return ""
		}
		if get(rows[0], "title", "subject", "content", "task", "标题", "主题", "任务名称", "任务") == "" {
			return nil, errors.New("CSV 缺 title / subject / content / 标题 列")
		}
		occ := map[string]int{}
		for _, row := range rows[1:] {
			if k := get(row, "type"); k != "" && k != "task" {
				p.Skipped++
				continue
			}
			title := strings.TrimSpace(get(row, "title", "subject", "content", "task", "标题", "主题", "任务名称", "任务"))
			if title == "" {
				p.Skipped++
				continue
			}
			lid := list("", first(get(row, "list", "列表", "project", "项目"), base))
			id := get(row, "id")
			if id == "" {
				key := lid + "|" + title
				occ[key]++
				id = fmt.Sprintf("%s|%d", title, occ[key])
			}
			status := strings.ToLower(get(row, "status", "done", "completed", "完成", "状态"))
			raw, _ := json.Marshal(row)
			add(Record{ID: Stable("csv", lid, id), Kind: "task", Title: title, List: lid, Due: get(row, "due", "due date", "date", "截止日期"), Notes: get(row, "notes", "description", "body", "备注"), Done: status == "true" || status == "1" || status == "completed" || status == "已完成", Source: raw})
		}
	default:
		return nil, errors.New("请选择 .tdl、.json、.csv 或 todo.txt 文件")
	}
	return p, nil
}
func dateTZ(s, tz string) string {
	if s == "" || tz == "" {
		return s
	}
	return s + " [" + tz + "]"
}
func first(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
func utf8bytes(b []byte) ([]byte, error) {
	if len(b) > 2 && ((b[0] == 255 && b[1] == 254) || (b[0] == 254 && b[1] == 255)) {
		le := b[0] == 255
		b = b[2:]
		if len(b)%2 != 0 {
			return nil, errors.New("UTF-16 文件长度异常")
		}
		a := make([]uint16, len(b)/2)
		for i := range a {
			if le {
				a[i] = binary.LittleEndian.Uint16(b[i*2:])
			} else {
				a[i] = binary.BigEndian.Uint16(b[i*2:])
			}
		}
		return []byte(string(utf16.Decode(a))), nil
	}
	b = bytes.TrimPrefix(b, []byte{239, 187, 191})
	if !utf8.Valid(b) {
		return nil, errors.New("请先将文件另存为 UTF-8 或带 BOM 的 UTF-16")
	}
	return b, nil
}
func (s *Store) Import(p *Preview) error {
	if len(p.Changes) == 0 && len(p.Blobs) == 0 {
		return nil
	}
	dir := filepath.Join(s.Dir, "imports")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	fp := filepath.Join(dir, Digest(p.Original)+strings.ToLower(filepath.Ext(p.Name)))
	if e := saveNew(fp, p.Original); e != nil && !os.IsExist(e) {
		return e
	}
	if p.Blobs != nil {
		for h, b := range p.Blobs {
			if e := s.Accept(h, b); e != nil {
				return e
			}
		}
		return nil
	}
	// Validate each batch before committing. Deterministic IDs make retry after interruption safe.
	blocks := [][]Change{}
	for i := 0; i < len(p.Changes); {
		end := i + 150
		if end > len(p.Changes) {
			end = len(p.Changes)
		}
		block := p.Changes[i:end]
		x, _ := json.Marshal(Event{1, ID(), Now(), block})
		if _, e := parse(Digest(x), x); e != nil {
			return e
		}
		blocks = append(blocks, block)
		i = end
	}
	for _, block := range blocks {
		if e := s.Save(block...); e != nil {
			return e
		}
	}
	return nil
}
