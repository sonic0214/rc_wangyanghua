# 项目介绍

本项目是一个通知/消息投递服务（notify-service），面向业务系统提供统一的 HTTP API，将业务数据转换为供应商请求并进行可靠投递。核心目标是“至少一次”送达语义：请求到达后先持久化，尝试同步发送，失败则进入补偿重试流程，并配合限流与熔断保护下游。

## 项目仓库结构

### 非代码目录说明
- `context/`: **作业相关文档,主要阅读这个**
   - topic.md：作业文档
   - personal_insight.md: 初始人工对于需求的理解，后续用于与AI的产出交叉比对。
   - ai协同实现过程.md: 记录该作业与AI协同开发的流程
   - AI使用说明.md: 作业要求的文档
   - 设计文档.md: 作业要求的文档
- `requirements/`: ai项目文档

### 代码仓库结构
- `cmd/server`: 服务入口与 HTTP 启动逻辑。
- `internal/`: 核心模块（adapter/api/config/middleware/repository/service/worker）。
- `configs/`: 服务配置（`config.yaml`）。
- `migrations/`: 数据库迁移脚本。
- `tests/`: 集成、冒烟、基准测试与测试工具。
- `scripts/`: 本地脚本（如初始化数据库）。


## 启动说明

前置依赖：Go 1.24、PostgreSQL（可使用 Docker）。

1. 启动数据库
   - `docker-compose up -d postgres`
2. 初始化数据库
   - `scripts/init-db.sh`
   - 可覆盖环境变量：`DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`
3. 启动服务
   - `go run ./cmd/server`

默认配置读取 `configs/config.yaml`，可调整端口、重试、限流、熔断等参数。

## 项目系统架构、核心设计

### 系统架构与核心设计
- 请求链路：`/notify` → API Handler → Notify Service → Adapter 转换 → HTTP Client 调用供应商。
- 可靠性策略：消息先持久化，再进行原地重试；失败进入补偿 Worker 定时重试。
- 保护机制：按 provider 限流、失败率熔断，避免下游被打爆。
- 错误分类：按 HTTP 状态码与网络错误归类，决定是否重试。
- MVP 不引入消息队列；后续可通过 MQ 做削峰填谷与解耦。