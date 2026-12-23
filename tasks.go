// Package main provides the shared, read-only data layer for the two native windows.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const maxPerSource = 30

type Task struct {
	ID, Source, Title, Stage, Time, Link string
	updated                              int64
}
type Snapshot struct {
	Tasks   []Task
	Warning string
}

var errOwners = errors.New("multiple accounts")
var errSchema = errors.New("unknown schema")
var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var uuidPattern = regexp.MustCompile("^[A-Fa-f0-9]{8}-[A-Fa-f0-9]{4}-[A-Fa-f0-9]{4}-[A-Fa-f0-9]{4}-[A-Fa-f0-9]{12}$")

func taskLink(scheme, id string) string {
	if scheme == "codex" && uuidPattern.MatchString(id) {
		return "codex://threads/" + id
	}
	if (scheme == "workbuddy" || scheme == "workbuddy-ai") && idPattern.MatchString(id) {
		return scheme + "://chat/" + id
	}
	return ""
}
func title(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "未命名对话"
	}
	if r := []rune(s); len(r) > 100 {
		return string(r[:99]) + "…"
	}
	return s
}
func epoch(s string) int64 {
	if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
		if v >= 1e12 {
			v /= 1000
		}
		if v < 4102444800 {
			return int64(v)
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Unix()
	}
	return 0
}
func relative(sec int64, now time.Time) string {
	if sec <= 0 {
		return "时间未知"
	}
	age := now.Unix() - sec
	switch {
	case age < -300:
		return "时间待核对"
	case age < 60:
		return "刚刚"
	case age < 3600:
		return fmt.Sprintf("%d 分钟前", age/60)
	case age < 86400:
		return fmt.Sprintf("%d 小时前", age/3600)
	}
	return time.Unix(sec, 0).In(now.Location()).Format("01/02")
}
func makeTask(scheme, id, name, status string, stamp int64, now time.Time) Task {
	t := Task{ID: id, Title: title(name), Source: "WorkBuddy", Stage: "recent", Time: relative(stamp, now), updated: stamp, Link: taskLink(scheme, id)}
	if scheme == "codex" {
		t.Source = "Codex"
	}
	switch strings.ToLower(status) {
	case "working", "inprogress", "running":
		if age := now.Unix() - stamp; stamp > 0 && age >= -300 && age <= 1200 {
			t.Stage = "running"
		}
	case "failed", "interrupted", "error", "aborted":
		t.Stage = "stopped"
	case "completed":
		t.Stage = "replied"
	}
	return t
}

// Only use known table and column names, never identifiers taken from the DB.
type columns map[string]bool

func schema(db *readDB, table string, required ...string) (columns, error) {
	rows, e := db.query("PRAGMA table_info(" + table + ")")
	if e != nil {
		return nil, e
	}
	c := columns{}
	for _, row := range rows {
		if len(row) > 1 {
			c[row[1]] = true
		}
	}
	for _, k := range required {
		if !c[k] {
			return nil, errSchema
		}
	}
	return c, nil
}
func (c columns) expr(fallback string, keys ...string) string {
	var parts []string
	for _, k := range keys {
		if c[k] {
			parts = append(parts, "nullif("+k+",'')")
		}
	}
	if len(parts) == 0 {
		return fallback
	}
	return "coalesce(" + strings.Join(parts, ",") + "," + fallback + ")"
}
func (c columns) owners(d *readDB, table string, keys ...string) error {
	var counts []string
	for _, k := range keys {
		if c[k] {
			counts = append(counts, "count(distinct nullif("+k+",''))")
		}
	}
	if len(counts) == 0 {
		return nil
	}
	result, err := d.query("select " + strings.Join(counts, ",") + " from " + table)
	if err != nil {
		return err
	}
	if len(result) != 1 {
		return errSchema
	}
	for _, s := range result[0] {
		if s != "0" && s != "1" {
			return errOwners
		}
	}
	return nil
}

// Prefer the main directory; an old sqlite/ copy may still be present after an upgrade.
func dbPath(home, stem string) string {
	for _, root := range []string{home, filepath.Join(home, "sqlite")} {
		entries, _ := os.ReadDir(root)
		path, best := "", -1
		for _, entry := range entries {
			s := entry.Name()
			if entry.IsDir() || !strings.HasPrefix(s, stem+"_") || !strings.HasSuffix(s, ".sqlite") {
				continue
			}
			n, e := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(s, stem+"_"), ".sqlite"))
			if e == nil && n > best {
				path, best = filepath.Join(root, s), n
			}
		}
		if path != "" {
			return path
		}
	}
	return ""
}

func codex(home string, now time.Time) ([]Task, error) {
	path := dbPath(home, "state")
	if path == "" {
		return nil, os.ErrNotExist
	}
	db, e := openRead(path)
	if e != nil {
		return nil, e
	}
	defer db.close()
	cols, e := schema(db, "threads", "id", "title", "archived", "source", "updated_at")
	if e != nil {
		return nil, e
	}
	filter := " where archived=0 and source='vscode'"
	if cols["thread_source"] {
		filter += " and thread_source in ('user','agent_created_thread')"
	}
	if cols["preview"] {
		filter += " and preview<>''"
	}
	if cols["originator"] {
		filter += " and coalesce(originator,'') not like '%bridge%'"
	}
	if e = cols.owners(db, "threads"+filter, "creator_account_id", "creator_user_id"); e != nil {
		return nil, e
	}
	// Some resumed threads use a different ID in history. Keep the original for navigation.
	historyID := "id"
	if cols["rollout_path"] {
		historyID = "case when instr(rollout_path,id||'_')>0 and substr(rollout_path,-6)='.jsonl' then substr(rollout_path,-42,36) else id end"
	}
	rows, e := db.query("select id,substr(" + cols.expr("''", "name", "title") + ",1,220),updated_at," + historyID + " from threads" + filter + " order by updated_at desc,id limit " + strconv.Itoa(maxPerSource))
	if e != nil || len(rows) == 0 {
		return nil, e
	}
	history, problem := openRead(dbPath(home, "thread_history"))
	if problem == nil {
		defer history.close()
	}
	tasks := make([]Task, 0, len(rows))
	for _, row := range rows {
		status, stamp := "", epoch(row[2])
		if problem == nil {
			var turn [][]string
			turn, problem = history.query("select status,started_at,completed_at from thread_turns where thread_id=? order by rollout_ordinal desc limit 1", row[3])
			if problem == nil && len(turn) > 0 {
				status = turn[0][0]
				if end := epoch(turn[0][2]); end > 0 {
					stamp = end
				} else {
					stamp = max(stamp, epoch(turn[0][1]))
				}
			}
		}
		tasks = append(tasks, makeTask("codex", row[0], row[1], status, stamp, now))
	}
	return tasks, problem
}
func workBuddy(path, scheme string, now time.Time) ([]Task, error) {
	if _, e := os.Stat(path); e != nil {
		return nil, e
	}
	db, e := openRead(path)
	if e != nil {
		return nil, e
	}
	defer db.close()
	cols, e := schema(db, "sessions", "id", "title")
	if e != nil {
		return nil, e
	}
	where := " where 1=1"
	if cols["deleted_at"] {
		where += " and (deleted_at is null or deleted_at=0)"
	}
	if cols["archived_at"] {
		where += " and (archived_at is null or archived_at=0)"
	}
	if cols["is_archived"] {
		where += " and coalesce(is_archived,0)=0"
	}
	if e = cols.owners(db, "sessions"+where, "user_id", "account_id"); e != nil {
		return nil, e
	}
	query := "select id,substr(" + cols.expr("''", "custom_title", "title") + ",1,220)," + cols.expr("''", "status") + "," + cols.expr("0", "last_activity_at", "updated_at", "created_at") + " as stamp from sessions" + where + " order by stamp desc,id limit " + strconv.Itoa(maxPerSource)
	rows, e := db.query(query)
	if e != nil {
		return nil, e
	}
	tasks := make([]Task, 0, len(rows))
	for _, r := range rows {
		tasks = append(tasks, makeTask(scheme, r[0], r[1], r[2], epoch(r[3]), now))
	}
	return tasks, nil
}

func loadAt(home, codeHome string, now time.Time) Snapshot {
	s := Snapshot{Tasks: []Task{}}
	var messages []string
	add := func(name string, rows []Task, err error) {
		s.Tasks = append(s.Tasks, rows...)
		switch {
		case err == nil || errors.Is(err, os.ErrNotExist):
			return
		case errors.Is(err, errOwners):
			messages = append(messages, name+" 有多个账号，已隐藏。")
		case len(rows) > 0:
			messages = append(messages, name+" 暂时读不到部分执行状态。")
		default:
			messages = append(messages, name+" 读取失败，请检查版本或文件权限。")
		}
	}
	rows, e := codex(codeHome, now)
	add("Codex", rows, e)
	for _, edition := range []string{"workbuddy", "workbuddy-ai"} {
		label := "WorkBuddy"
		if edition == "workbuddy-ai" {
			label += " 国际版"
		}
		rows, e = workBuddy(filepath.Join(home, "."+edition, "workbuddy.db"), edition, now)
		add(label, rows, e)
	}
	sort.SliceStable(s.Tasks, func(i, j int) bool {
		a, b := s.Tasks[i], s.Tasks[j]
		if (a.Stage == "running") != (b.Stage == "running") {
			return a.Stage == "running"
		}
		return a.updated > b.updated
	})
	s.Warning = strings.Join(messages, " ")
	return s
}
func loadSnapshot() Snapshot {
	home, e := os.UserHomeDir()
	if e != nil || home == "" {
		return Snapshot{Tasks: []Task{}, Warning: "无法定位用户目录。"}
	}
	ch := os.Getenv("CODEX_HOME")
	if ch == "" {
		ch = filepath.Join(home, ".codex")
	}
	return loadAt(home, ch, time.Now())
}
