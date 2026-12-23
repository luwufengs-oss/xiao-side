package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, path, sql string) {
	t.Helper()
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("SQLite CLI required for generating test fixtures")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sqlite3", path)
	cmd.Stdin = strings.NewReader(sql)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v: %s", e, b)
	}
}
func TestFirstRun(t *testing.T) {
	root := t.TempDir()
	ch := filepath.Join(root, ".codex")
	now := time.Unix(1800000000, 0)
	if s := loadAt(root, ch, now); len(s.Tasks) != 0 || s.Warning != "" {
		t.Fatal(s)
	}
	if list, _ := os.ReadDir(root); len(list) != 0 {
		t.Fatal("Unexpected data on first run")
	}
	id := "11111111-2222-3333-4444-555555555555"
	newer := "66666666-7777-8888-9999-000000000000"
	fixture(t, filepath.Join(ch, "state_5.sqlite"), `
    CREATE TABLE threads(id,title,name,updated_at,source,thread_source,archived,rollout_path,creator_account_id);
    INSERT INTO threads VALUES
    ('`+id+`','old','第一项',1799999940,'vscode','user',0,'`+id+"_"+newer+`.jsonl',1),
    ('b','已归档','',1799999999,'vscode','user',1,'',1),
    ('c','后台','',1799999999,'vscode','subagent',0,'',1),
    ('d','命令行','',1799999999,'cli','user',0,'',1);`)
	s := loadAt(root, ch, now)
	if len(s.Tasks) != 1 || s.Tasks[0].Stage != "recent" || s.Warning == "" {
		t.Fatal("missing history", s)
	}
	fixture(t, filepath.Join(ch, "sqlite", "thread_history_1.sqlite"), `
    CREATE TABLE thread_turns(thread_id,status,started_at,completed_at,rollout_ordinal);
    INSERT INTO thread_turns VALUES ('`+newer+`','completed',100,120,1),('`+newer+`','inProgress',1799999940,NULL,2);`)
	wb := filepath.Join(root, ".workbuddy", "workbuddy.db")
	fixture(t, wb, `
    CREATE TABLE sessions(id,title,custom_title,status,last_activity_at,deleted_at,user_id);
    INSERT INTO sessions VALUES ('t1','测试','用户标题','working',1799999999000,NULL,1),
    ('t2','已删除','','working',1799999999000,1,1),('t3','未识别','','pending',1799999030000,NULL,1);`)
	fixture(t, filepath.Join(root, ".workbuddy-ai", "workbuddy.db"), `
    CREATE TABLE sessions(id,title,status,updated_at);
    INSERT INTO sessions VALUES ('t4','标题','unknown',1799999960000);`)
	s = loadAt(root, ch, now)
	if len(s.Tasks) != 4 || s.Warning != "" {
		t.Fatal(s)
	}
	a, b, c, d := s.Tasks[0], s.Tasks[1], s.Tasks[2], s.Tasks[3]
	if a.Stage != "running" || a.Title != "用户标题" || a.Link != "workbuddy://chat/t1" || a.Time != "刚刚" {
		t.Fatal(a)
	}
	if b.Title != "第一项" || b.Stage != "running" || b.Link != "codex://threads/"+id || b.Time != "1 分钟前" {
		t.Fatal(b)
	}
	if c.Link != "workbuddy-ai://chat/t4" || c.Stage != "recent" || d.Stage != "recent" {
		t.Fatal(c, d)
	}
	fixture(t, wb, "INSERT INTO sessions VALUES('t5','other',NULL,'working',1799999999000,NULL,2);")
	s = loadAt(root, ch, now)
	if !strings.Contains(s.Warning, "多个账号") || len(s.Tasks) != 2 {
		t.Fatal(s)
	}
	fixture(t, filepath.Join(ch, "state_5.sqlite"), "UPDATE threads SET creator_account_id=2,archived=0 WHERE id='b';")
	s = loadAt(root, ch, now)
	if !strings.Contains(s.Warning, "Codex") || len(s.Tasks) != 1 || s.Tasks[0].Link != "workbuddy-ai://chat/t4" {
		t.Fatal(s)
	}
}
func TestStatusAndLinks(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for status, want := range map[string]string{"inProgress": "running", "completed": "replied", "failed": "stopped", "interrupted": "stopped", "unrecognized": "recent"} {
		row := makeTask("codex", "invalid", "示例", status, now.Unix(), now)
		if row.Stage != want || row.Link != "" {
			t.Fatal(row)
		}
	}
	if makeTask("workbuddy", "old", "示例", "working", now.Unix()-1201, now).Stage != "recent" {
		t.Fatal("stale working status")
	}
	for _, id := range []string{"../file", "?key=value", "b#x", "a\nb", "https://example.org", ""} {
		if taskLink("workbuddy", id) != "" || taskLink("codex", id) != "" {
			t.Fatal(id)
		}
	}
	if taskLink("https", "id") != "" {
		t.Fatal("non-host link")
	}
}
