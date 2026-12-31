package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSQLiteCRUDAndGroups(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	now := time.Now()

	// 分组
	g1 := Group{ID: "grp_1", Kind: GroupKindConnection, Name: "生产", CreatedAt: now}
	g2 := Group{ID: "grp_2", Kind: GroupKindQuery, Name: "报表", CreatedAt: now}
	for _, g := range []Group{g1, g2} {
		if err := s.SaveGroup(g); err != nil {
			t.Fatalf("save group: %v", err)
		}
	}
	if got := s.Groups(GroupKindConnection); len(got) != 1 || got[0].Name != "生产" {
		t.Fatalf("connection groups = %+v", got)
	}
	if got := s.Groups(GroupKindQuery); len(got) != 1 || got[0].Name != "报表" {
		t.Fatalf("query groups = %+v", got)
	}
	if err := s.SaveGroup(Group{ID: "grp_3", Kind: GroupKindConnection, Name: "生产", CreatedAt: now}); err == nil {
		t.Fatalf("duplicate group name in same kind should fail")
	}
	g1.Name = "生产环境"
	if err := s.SaveGroup(g1); err != nil {
		t.Fatalf("rename group: %v", err)
	}
	if gg, _ := s.Group("grp_1"); gg.Name != "生产环境" {
		t.Fatalf("rename not persisted: %+v", gg)
	}

	// 数据源：记住账号密码状态与分组
	c := Connection{
		ID: "conn_1", Name: "本地", Host: "127.0.0.1", Port: 3306, User: "root",
		Charset: "utf8mb4", ConnectTimeout: 8, AccessMode: ModeAdmin, GroupID: "grp_1",
		HasPassword: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.SaveConnection(c); err != nil {
		t.Fatalf("save conn: %v", err)
	}
	got, ok := s.Connection("conn_1")
	if !ok || got.User != "root" || !got.HasPassword || got.GroupID != "grp_1" || got.AccessMode != ModeAdmin {
		t.Fatalf("connection = %+v ok=%v", got, ok)
	}
	c.Name = "本地开发"
	c.HasPassword = false
	c.GroupID = ""
	if err := s.SaveConnection(c); err != nil {
		t.Fatalf("update conn: %v", err)
	}
	list := s.Connections()
	if len(list) != 1 || list[0].Name != "本地开发" || list[0].HasPassword || list[0].GroupID != "" {
		t.Fatalf("connections = %+v", list)
	}

	// 收藏与分组
	f := Favorite{ID: "fav_1", ConnectionID: "conn_1", Database: "testdb", GroupID: "grp_2", Title: "日报", SQL: "SELECT 1", CreatedAt: now}
	if err := s.AddFavorite(f); err != nil {
		t.Fatalf("add fav: %v", err)
	}
	f.Title = "日报（新）"
	f.GroupID = ""
	if err := s.AddFavorite(f); err != nil {
		t.Fatalf("update fav: %v", err)
	}
	favs := s.Favorites()
	if len(favs) != 1 || favs[0].Title != "日报（新）" || favs[0].GroupID != "" {
		t.Fatalf("favorites = %+v", favs)
	}

	// 删除分组：成员回到未分组
	f.GroupID = "grp_2"
	_ = s.AddFavorite(f)
	c.GroupID = "grp_1"
	_ = s.SaveConnection(c)
	if err := s.DeleteGroup("grp_1"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	if got, _ := s.Connection("conn_1"); got.GroupID != "" {
		t.Fatalf("connection group not cleared: %+v", got)
	}
	if err := s.DeleteGroup("grp_2"); err != nil {
		t.Fatalf("delete group 2: %v", err)
	}
	if fav, _ := s.Favorite("fav_1"); fav.GroupID != "" {
		t.Fatalf("favorite group not cleared: %+v", fav)
	}

	// 历史与设置
	for _, id := range []string{"h1", "h2"} {
		if err := s.AddHistory(HistoryItem{ID: id, ConnectionID: "conn_1", Database: "testdb", SQL: "SELECT " + id, Success: true, ElapsedMs: 3, ExecutedAt: now}); err != nil {
			t.Fatalf("add history: %v", err)
		}
	}
	if h := s.History(); len(h) != 2 || h[0].ID != "h2" {
		t.Fatalf("history order = %+v", h)
	}
	if err := s.ClearHistory(); err != nil || len(s.History()) != 0 {
		t.Fatalf("clear history failed: %v", err)
	}
	if err := s.SetSetting("theme", "dark"); err != nil {
		t.Fatalf("set setting: %v", err)
	}

	// 关闭后重新打开：数据持久化
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	if s2.Setting("theme") != "dark" {
		t.Fatalf("setting lost after reopen")
	}
	if _, ok := s2.Connection("conn_1"); !ok {
		t.Fatalf("connection lost after reopen")
	}
	if _, ok := s2.Favorite("fav_1"); !ok {
		t.Fatalf("favorite lost after reopen")
	}
	if _, err := os.Stat(filepath.Join(dir, "querynest.db")); err != nil {
		t.Fatalf("sqlite file missing: %v", err)
	}
}

func TestLegacyJSONMigration(t *testing.T) {
	dir := t.TempDir()
	legacy := legacyData{
		Connections: []Connection{{
			ID: "conn_old", Name: "旧连接", Host: "127.0.0.1", Port: 3306, User: "root",
			AccessMode: ModeNormal, HasPassword: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}},
		History:   []HistoryItem{{ID: "h_old", ConnectionID: "conn_old", SQL: "SELECT 1", Success: true, ExecutedAt: time.Now()}},
		Favorites: []Favorite{{ID: "fav_old", ConnectionID: "conn_old", Title: "旧收藏", SQL: "SELECT 2", CreatedAt: time.Now()}},
		Settings:  map[string]string{"theme": "light"},
	}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open with legacy json: %v", err)
	}
	if _, ok := s.Connection("conn_old"); !ok {
		t.Fatalf("legacy connection not imported")
	}
	if fav, ok := s.Favorite("fav_old"); !ok || fav.Title != "旧收藏" {
		t.Fatalf("legacy favorite not imported")
	}
	if len(s.History()) != 1 || s.Setting("theme") != "light" {
		t.Fatalf("legacy history/settings not imported")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json.migrated")); err != nil {
		t.Fatalf("legacy file not renamed: %v", err)
	}
	s.Close()
	// 再次打开不会重复导入
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if len(s2.Connections()) != 1 || len(s2.Favorites()) != 1 {
		t.Fatalf("duplicate import detected")
	}
}
