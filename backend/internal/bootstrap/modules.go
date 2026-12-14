package bootstrap

import (
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/agent/eval"
	"github.com/c926694/Forgedata/backend/internal/agent/llm"
	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
	"github.com/c926694/Forgedata/backend/internal/modules/catalog"
	"github.com/c926694/Forgedata/backend/internal/modules/development"
	"github.com/c926694/Forgedata/backend/internal/modules/identity"
	"github.com/c926694/Forgedata/backend/internal/modules/mcp"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/modules/workbench"
	"github.com/c926694/Forgedata/backend/internal/modules/workspace"
	"github.com/hibiken/asynq"
	goredis "github.com/redis/go-redis/v9"
)

type Modules struct {
	Engine      query.Engine
	Agent       *agent.Runtime
	Evaluator   *eval.Runner
	Identity    *identity.Service
	Workspace   *workspace.Service
	Catalog     *catalog.Service
	Workbench   *workbench.Service
	Development *development.Service
	MCP         *mcp.Service
}

func NewModules(cfg config.Config, db *mysql.Pool, cache *goredis.Client, redisOpt asynq.RedisClientOpt) (Modules, error) {
	engine := query.NewEngine(db.App, db.Reader, cache)
	llmClient, err := llm.NewClient(cfg.OpenAI)
	if err != nil {
		return Modules{}, err
	}
	runtime, err := agent.NewRuntime(engine, llmClient, cfg.SkillsDir)
	if err != nil {
		return Modules{}, err
	}

	return Modules{
		Engine:      engine,
		Agent:       runtime,
		Evaluator:   eval.NewRunner(runtime),
		Identity:    identity.NewService(identity.NewStore(db.App, cache), engine, cfg, redisOpt),
		Workspace:   workspace.NewService(workspace.NewStore(db.App, db.Reader), runtime, redisOpt),
		Catalog:     catalog.NewService(catalog.NewStore(db.App), engine, runtime, cfg, redisOpt),
		Workbench:   workbench.NewService(workbench.NewStore(db.App), engine, runtime, cfg),
		Development: development.NewService(development.NewStore(db.App), engine, runtime, redisOpt),
		MCP:         mcp.NewService(engine),
	}, nil
}
