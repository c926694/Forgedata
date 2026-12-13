# Forgedata 智能问数平台

面向电商运营团队，提供自然语言问数、SQL 编辑、业务看板、元数据管理与任务运维页面。前端使用 React，后端和 Agent 使用 Go，API 服务使用 Gin，数据存储使用 MySQL 和 Redis。

## 启动服务

按照 `.env.example` 配置项目根目录的 `.env`。在根目录执行 `docker compose up -d`。MySQL 首次创建数据卷时会执行 `backend/migrations`。已有数据卷需要按编号执行尚未应用的 SQL 文件。

将 BAAI/bge-small-zh-v1.5 模型目录配置为 `FORGEDATA_EMBEDDING_MODEL_DIR`，在已安装 FastAPI、sentence-transformers 和 uvicorn 的 Python 环境中运行以下命令。

```sh
python -m uvicorn scripts.local_embeddings:app --host 127.0.0.1 --port 21435
```

在 `backend` 目录的两个终端中分别运行 `go run ./cmd/worker` 和 `go run ./cmd/server`。

## Agent 与 Skill

`agent.NewRuntime` 启动时读取 `skills/*/SKILL.md` 的 YAML 元数据。意图分类直接调用模型。进入执行阶段后，Agent 根据当前职责、任务、Skill 名称和描述选择零个或多个 Skill，选中后读取正文。运行事件 `skills_selected` 记录选择结果，`skill_loaded` 记录正文加载。选择和执行两次模型请求的用量单独记录。新增 Skill 需要提供 name 和 description，并重启服务以刷新目录。AllowedTools 保存元数据，当前执行权限由后端控制。

回归评测按数据批次执行，每个用例使用独立会话。个人默认筛选条件不参与评测。关闭记忆组额外禁用用例内的对话历史。

## 营销活动

在项目根目录使用安装了 pandas 和 pyreadr 的 Python 环境执行 `python scripts/import_campaigns.py 数据目录`。数据目录应包含 Complete Journey 的 campaign_descriptions.rda、campaigns.rda、coupons.rda、coupon_redemptions.rda、products.rda 和 transactions.rds。API 从 `.local/campaigns.json` 读取公开样本统计。在 `backend` 目录运行 `go run ./cmd/journey`，将同一次生成的三个 CSV 导入 MySQL。该命令在一个事务中刷新 `journey_lines`、`campaign_sales` 和 `campaign_audiences`。拥有整个数据集访问权限的账号可以在问数页面选择营销业务域。

## 启动前端

使用 Node.js 22.12 或更高版本，在仓库根目录执行以下命令。

```sh
npm ci
npm run dev
```

Vite 默认监听 `127.0.0.1:24110`，将 `/api` 和 `/health` 转发至 `127.0.0.1:24100`。登录、问数和 SQL 编程助手需要该端口提供兼容的后端服务。

## 检查与构建

```sh
npm run typecheck
npm run build
```

构建结果位于 `dist/frontend`。页面源码位于 `frontend/src/features`，HTTP 请求和问数 SSE 事件处理位于 `frontend/src/shared/api.ts`。
