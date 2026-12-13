package agent

import (
	"encoding/json"
	"testing"
)

func TestSkillCatalog(t *testing.T) {
	c, err := discoverSkills("../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.summaries) == 0 {
		t.Fatal("未读取 Skill 目录")
	}
	raw, err := json.Marshal(c.summaries)
	if err != nil {
		t.Fatal(err)
	}
	var summaries []map[string]string
	if err = json.Unmarshal(raw, &summaries); err != nil {
		t.Fatal(err)
	}
	for _, entry := range summaries {
		if len(entry) != 2 || entry["name"] == "" || entry["description"] == "" {
			t.Fatal(entry)
		}
		meta := c.entries[entry["name"]]
		if meta.Instructions != "" || meta.Path == "" {
			t.Fatal(meta.Name)
		}
		loaded, err := c.load(meta.Name)
		if err != nil || loaded.Instructions == "" || c.entries[meta.Name].Instructions != "" {
			t.Fatal(meta.Name, err)
		}
	}
	if _, err = c.load("../SKILL.md"); err == nil {
		t.Fatal("应拒绝目录以外的文件")
	}
}
