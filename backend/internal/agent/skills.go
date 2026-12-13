package agent

import (
	"errors"
	"github.com/adrg/frontmatter"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/query"
	"os"
	"path/filepath"
)

type skill struct {
	Name    string
	Actions []string
}

func NewRuntime(db *platform.DB, model *Model, root string) (*Runtime, error) {
	rt := &Runtime{Engine: query.Engine{DB: db}, model: model, skills: map[string]string{}}
	paths, err := filepath.Glob(filepath.Join(root, "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		_, meta, err := readSkill(path)
		if err != nil {
			return nil, err
		}
		for _, action := range meta.Actions {
			if rt.skills[action] != "" {
				return nil, errors.New("Skill 能力重复 " + action)
			}
			rt.skills[action] = path
		}
	}
	for _, action := range []string{"sql.generate", "sql.review", "sql.repair", "analysis.plan", "result.review"} {
		if rt.skills[action] == "" {
			return nil, errors.New("缺少 Skill " + action)
		}
	}
	return rt, nil
}
func readSkill(path string) (string, skill, error) {
	var meta skill
	f, err := os.Open(path)
	if err != nil {
		return "", meta, err
	}
	defer f.Close()
	b, err := frontmatter.Parse(f, &meta)
	return string(b), meta, err
}
