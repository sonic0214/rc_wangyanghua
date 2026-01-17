# 仓库指南

## 项目结构与模块组织
- `cmd/server`: 服务入口与 HTTP 启动逻辑。
- `internal/`: 核心代码（adapter、api、config、middleware、repository、service、worker）。
- `configs/config.yaml`: 运行时配置默认值。
- `migrations/`: 数据库结构（从 `001_create_messages.sql` 开始）。
- `tests/`: 集成、冒烟、基准测试与通用测试工具。
- `scripts/`: 本地辅助脚本（如 `init-db.sh`）。
- `requirements/`, `context/`, `设计文档.md`: 需求与设计文档。

## 构建、测试与本地开发命令
- `docker-compose up -d postgres`: 启动本地 Postgres。
- `scripts/init-db.sh`: 创建数据库并执行基础迁移。
  - 可通过 `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` 覆盖默认值。
- `go run ./cmd/server`: 启动服务（读取 `configs/config.yaml`）。
- `go test ./...`: 运行全部测试（默认使用内存 SQLite）。
- `TEST_DB=postgres go test ./...`: 使用 Postgres 跑测试；按需设置 `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`。
- `go test -bench=. ./tests/benchmark`: 运行 API 基准测试。

## 代码风格与命名规范
- 使用 Go 1.24 工具链，提交前执行 `gofmt`。
- 遵循 Go 规范命名：包名小写，导出标识符用 `UpperCamel`。
- 测试文件命名为 `*_test.go`，测试辅助放在 `tests/testutil`。
- YAML 键使用 snake_case，与 `configs/config.yaml` 保持一致。

## 测试指南
- 采用 Go `testing` 包；集成测试位于 `tests/integration`。
- 改动 `internal/` 逻辑时补充对应单元测试。
- API 行为变更需覆盖 `/notify` 与 `/notify/:message_id` 的集成用例。

## 提交与 PR 规范
- 当前无固定提交规范，建议用简短动词开头的摘要（如“Add retry worker backoff”）。
- PR 需包含：变更概述、已执行的测试命令、配置或迁移的影响说明。
- 若 API 有变更，提供请求/响应示例。
