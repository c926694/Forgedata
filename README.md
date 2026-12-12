# Forgedata 智能问数平台

面向电商运营团队，提供自然语言问数、SQL 编辑、业务看板、元数据管理与任务运维页面。当前仓库包含 React 前端，Go 后端、Agent 和服务端 API 待实现。

## 启动前端

使用 Node.js 22.12 或更高版本，在仓库根目录执行以下命令。

```sh
npm ci
npm run dev
```

Vite 默认监听 `127.0.0.1:23110`，将 `/api` 和 `/health` 转发至 `127.0.0.1:23100`。登录、问数和 SQL 编程助手需要该端口提供兼容的后端服务。

## 检查与构建

```sh
npm run typecheck
npm run build
```

构建结果位于 `dist/frontend`。页面源码位于 `frontend/src/features`，HTTP 请求和问数 SSE 事件处理位于 `frontend/src/shared/api.ts`。
