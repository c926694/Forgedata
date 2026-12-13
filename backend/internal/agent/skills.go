package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/adrg/frontmatter"
	"gopkg.in/yaml.v2"
)

type Skill struct {
	Name         string   `json:"name" yaml:"name"`
	Description  string   `json:"description" yaml:"description"`
	Instructions string   `json:"instructions" yaml:"-"`
	Path         string   `json:"path" yaml:"-"`
	AllowedTools []string `json:"allowed_tools,omitempty" yaml:"allowed-tools,omitempty"`
}

type skillSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type skillCatalog struct {
	entries   map[string]Skill
	summaries []skillSummary
}

func discoverSkills(root string) (skillCatalog, error) {
	catalog := skillCatalog{entries: make(map[string]Skill)}
	if _, err := os.Stat(root); err != nil {
		return catalog, err
	}
	paths, err := filepath.Glob(filepath.Join(root, "*", "SKILL.md"))
	if err != nil {
		return catalog, err
	}
	for _, path := range paths {
		skill, err := readMetadata(path)
		if err != nil {
			return catalog, fmt.Errorf("%s: %w", path, err)
		}
		if _, exists := catalog.entries[skill.Name]; exists {
			return catalog, fmt.Errorf("Skill 名称重复 %s", skill.Name)
		}
		catalog.entries[skill.Name] = skill
		catalog.summaries = append(catalog.summaries, skillSummary{skill.Name, skill.Description})
	}
	return catalog, nil
}

func readMetadata(path string) (Skill, error) {
	var skill Skill
	f, err := os.Open(path)
	if err != nil {
		return skill, err
	}
	defer f.Close()
	// Markdown 正文位于第二个 YAML 文档分隔符之后。
	if err = yaml.NewDecoder(f).Decode(&skill); err != nil {
		return skill, err
	}
	if strings.TrimSpace(skill.Name) == "" || strings.TrimSpace(skill.Description) == "" {
		return skill, fmt.Errorf("Skill 缺少名称或描述")
	}
	skill.Path = path
	return skill, nil
}

func (c skillCatalog) load(name string) (Skill, error) {
	skill, ok := c.entries[name]
	if !ok {
		return Skill{}, fmt.Errorf("未知 Skill %q", name)
	}
	f, err := os.Open(skill.Path)
	if err != nil {
		return Skill{}, err
	}
	defer f.Close()
	var meta Skill
	body, err := frontmatter.MustParse(f, &meta)
	if err != nil {
		return Skill{}, err
	}
	skill.Instructions = strings.TrimSpace(string(body))
	if skill.Instructions == "" {
		return Skill{}, fmt.Errorf("Skill %s 缺少正文", name)
	}
	return skill, nil
}
