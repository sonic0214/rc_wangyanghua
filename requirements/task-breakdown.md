# API 通知系统 - 开发任务拆解（项目视角 + 用户故事）

> 依据 PRD 与技术设计文档拆解。任务以用户故事组织（US1/US2/...），每个故事可独立实现与验证。
> 每个任务粒度为“方法实现级别”，单任务执行时间 ≤ 1 小时；每个任务聚焦单一模块/变更点。
> 每个用户故事必须先列测试任务（TDD：红→绿→重构），再列实现任务。

---

## US0：系统可运行基础设施（服务可启动 + 配置 + DB + HTTP 客户端）

> 作为系统/开发人员，希望服务能通过配置启动、连接数据库、具备可用的 HTTP 客户端与基础依赖，保证后续功能可落地。
>
> **前置依赖：** 无

**测试任务（TDD：红→绿→重构）**
- [x] T01 配置加载：加载 YAML 并校验各字段类型/默认值解析正确。
   - 文件：`internal/config/config_test.go`
- [x] T02 配置文件不存在时返回错误。
   - 文件：`internal/config/config_test.go`
- [x] T03 必填字段缺失时返回错误（如 database.host）。
   - 文件：`internal/config/config_test.go`
- [x] T04 数值类型错误时返回错误（如 port 为字符串）。
   - 文件：`internal/config/config_test.go`
- [x] T05 HTTP 客户端构建：校验超时与连接池参数被正确设置。
   - 文件：`internal/httpclient/client_test.go`
- [x] T06 数据库连接初始化：dsn 组装正确（不实际连库，可断言字符串）。
   - 文件：`internal/repository/db_test.go`

**实现任务（单点变更）**
- [x] I01 实现配置结构体与 `Load` 方法。
   - 文件：`internal/config/config.go`
- [x] I02 补齐配置样例文件（含 server/database/http_client/retry/worker/rate_limit/circuit_breaker）。
   - 文件：`configs/config.yaml`
- [x] I03 新增 DB 初始化方法 `NewDB(dsn)` 与 dsn 构建函数。
   - 文件：`internal/repository/db.go`
- [x] I04 新增 HTTP 客户端构建函数 `NewHTTPClient(cfg HTTPClientConfig)`。
   - 文件：`internal/httpclient/client.go`
- [x] I05 新增迁移脚本（messages 表 + 索引 + 唯一约束）。
   - 文件：`migrations/001_create_messages.sql`
- [x] I06 新增本地开发 DB 容器编排（Postgres）。
   - 文件：`docker-compose.yml`
- [x] I07 新增数据库初始化脚本（建库 + 迁移）。
   - 文件：`scripts/init-db.sh`
- [x] I08 主入口编排：加载配置、初始化 DB/Repo/Registry/Middleware/Service、注册路由、启动 Worker、优雅关停。
   - 文件：`cmd/server/main.go`

**验收清单**
- [x] A01 服务可通过 `configs/config.yaml` 启动。
- [x] A02 本地 docker Postgres 可启动，并可执行初始化脚本完成建库与迁移。
- [x] A03 HTTP 客户端与 DB 初始化参数可被测试验证。
- [x] A04 迁移脚本存在且包含 `messages` 表与 `uk_biz_provider` 约束。

---

## US1：业务系统发送通知（统一入口 + 适配器转换 + 同步发送）

> **前置依赖：** US0（基础设施）

**测试任务（TDD：红→绿→重构）**
- [x] T07 测试 Adapter 接口的 Transform 方法（成功转换/转换失败）。
   - 文件：`internal/adapter/adapter_test.go`
- [x] T08 API Handler 请求绑定与参数校验测试（缺 provider/biz_id/data 返回 400）。
   - 文件：`internal/api/handler_test.go`
- [x] T09 API Provider 不存在返回 404。
   - 文件：`internal/api/handler_test.go`
- [x] T10 Service 幂等路径测试（同 biz_id+provider 再次调用返回 duplicate）。
   - 文件：`internal/service/notify_service_test.go`
- [x] T11 Adapter Registry 查找测试（provider 存在/不存在）。
   - 文件：`internal/adapter/registry_test.go`
- [x] T12 MessageRepo Create/FindByBizIDAndProvider 基本用例测试。
   - 文件：`internal/repository/message_repo_test.go`
- [x] T13 NotifyService 成功发送路径测试（adapter.Transform + httpClient.Do 返回 2xx）。
   - 文件：`internal/service/notify_service_test.go`

**实现任务（单点变更）**
- [x] I09 定义 `Adapter` 接口（Name/Transform/ClassifyError）。
   - 文件：`internal/adapter/adapter.go`
- [x] I10 定义请求/响应结构体与校验标签。
   - 文件：`internal/api/request.go`
- [x] I11 定义响应结构体（POST/GET 返回体）。
   - 文件：`internal/api/response.go`
- [x] I12 实现 `POST /notify` handler（绑定、调用 service、按状态码返回）。
   - 文件：`internal/api/handler.go`
- [x] I13 实现 `Registry`（注册/获取/列举）。
   - 文件：`internal/adapter/registry.go`
- [x] I14 实现 `Message` 模型与状态常量（含 JSONB mapping）。
   - 文件：`internal/model/message.go`
- [x] I15 实现 `MessageRepo.Create`、`FindByBizIDAndProvider`。
   - 文件：`internal/repository/message_repo.go`
- [x] I16 实现 `NotifyService.SendNotify` 主流程（参数校验、幂等、持久化、发送）。
   - 文件：`internal/service/notify_service.go`
- [x] I17 实现示例适配器 `AdSystemAAdapter` 的 `Name/Transform`（ClassifyError 留空，US2 补充）。
   - 文件：`internal/adapter/ad_system_a.go`
- [x] I18 在主入口注册路由与适配器。
   - 文件：`cmd/server/main.go`

**验收清单**
- [x] A05 `POST /notify` 在 provider 存在时返回 200/202（根据结果）。
- [x] A06 能通过适配器转换 payload 并发送 HTTP 请求。
- [x] A07 幂等命中返回 `duplicate`，携带原 message_id。

---

## US2：失败自动重试（同步原地重试 + 错误分类）

> **前置依赖：** US0（基础设施）、US1（消息持久化）

**测试任务（TDD：红→绿→重构）**
- [x] T14 NotifyService 同步重试：连续 5xx/超时，重试 3 次后进入 retrying。
   - 文件：`internal/service/notify_service_test.go`
- [x] T15 NotifyService 重试成功：前两次失败、第三次成功返回 success。
   - 文件：`internal/service/notify_service_test.go`
- [x] T16 ErrorClassifier HTTP 状态码分类：5xx/408/429 可重试，4xx 不可重试。
   - 文件：`internal/adapter/error_classifier_test.go`
- [x] T17 ErrorClassifier 网络错误分类：连接超时可重试，TLS 错误不可重试。
   - 文件：`internal/adapter/error_classifier_test.go`
- [x] T18 ErrorDetail.FormatError 格式化测试（含 HTTP 状态码和响应体截断）。
   - 文件：`internal/model/error_test.go`

**实现任务（单点变更）**
- [x] I19 定义 `ErrorDetail` 模型（Category/StatusCode/Message/ResponseBody/FormatError）。
   - 文件：`internal/model/error.go`
- [x] I20 实现 `DefaultErrorClassifier.classifyHTTPStatus`（细粒度状态码分类）。
   - 文件：`internal/adapter/error_classifier.go`
- [x] I21 实现 `DefaultErrorClassifier.classifyNetworkError`（TLS/DNS/连接错误分类）。
   - 文件：`internal/adapter/error_classifier.go`
- [x] I22 更新适配器示例（AdSystemAAdapter）实现 `ClassifyError` 方法。
   - 文件：`internal/adapter/ad_system_a.go`
- [x] I23 实现 `sendWithRetry`（最多 3 次，无间隔，使用 ErrorDetail 判断）。
   - 文件：`internal/service/notify_service.go`
- [x] I24 实现 `doSend`（返回 ErrorDetail，读取响应体并分类）。
   - 文件：`internal/service/notify_service.go`
- [x] I25 在 `SendNotify` 中接入 `sendWithRetry`，并更新状态/错误。
   - 文件：`internal/service/notify_service.go`

**验收清单**
- [x] A08 5xx/超时/429 触发最多 3 次原地重试。
- [x] A09 重试成功返回 `success`。
- [x] A10 重试耗尽返回 `retrying` 并进入补偿队列。

---

## US3：异步补偿重试（Worker 扫描 + 指数退避 + 并发处理）

> **前置依赖：** US0（基础设施）、US1（消息持久化）、US2（错误分类）

**测试任务（TDD：红→绿→重构）**
- [x] T19 Worker 选择 retrying 且 next_retry_at <= now 的消息。
  - 文件：`internal/worker/retry_worker_test.go`
- [x] T20 Worker 超过 10 分钟标记 dead。
  - 文件：`internal/worker/retry_worker_test.go`
- [x] T21 Worker 成功发送后标记 success。
  - 文件：`internal/worker/retry_worker_test.go`
- [x] T22 Worker 重试失败后更新 retry_count 与 next_retry_at（指数退避）。
  - 文件：`internal/worker/retry_worker_test.go`
- [x] T23 Worker 并发处理 10 条消息，验证并发度限制（信号量）。
  - 文件：`internal/worker/retry_worker_test.go`
- [x] T24 Worker 处理过程中服务关闭，验证优雅退出（context.Done）。
  - 文件：`internal/worker/retry_worker_test.go`
- [x] T25 Worker 并发处理 10 条消息，验证并发度限制（信号量）。
   - 文件：`internal/worker/retry_worker_test.go`
- [x] T26 Worker 处理过程中服务关闭，验证优雅退出（context.Done）。
   - 文件：`internal/worker/retry_worker_test.go`

**实现任务（单点变更）**
- [x] I26 实现 `MessageRepo.FindRetryable` 与 `Update`。
   - 文件：`internal/repository/message_repo.go`
- [x] I27 实现 `RetryWorker.Run/processBatch/processOne`（持续消费模式）。
   - 文件：`internal/worker/retry_worker.go`
- [x] I28 实现 `calcNextRetryTime` 指数退避（base × 2^retryCount，上限 1 分钟）。
   - 文件：`internal/worker/retry_worker.go`
- [x] I29 实现 `doSend`（返回 ErrorDetail，使用适配器分类错误）。
   - 文件：`internal/worker/retry_worker.go`
- [x] I30 在 `cmd/server/main.go` 启动 Worker。
   - 文件：`cmd/server/main.go`

**验收清单**
- [x] A11 retrying 消息被周期性扫描并重试。
- [x] A12 超过 10 分钟自动标记 dead。
- [x] A13 成功后标记 success 并停止重试。

---

## US4：限流保护（按 provider）

> **前置依赖：** US0（基础设施）、US1（消息持久化）

**测试任务（TDD：红→绿→重构）**
- [x] T27 RateLimiter.Allow 在超出 QPS 时返回 false。
   - 文件：`internal/middleware/rate_limiter_test.go`
- [x] T28 不同 provider 的限流互不影响。
   - 文件：`internal/middleware/rate_limiter_test.go`
- [x] T29 限流恢复后请求正常通过（令牌桶重新填充）。
   - 文件：`internal/middleware/rate_limiter_test.go`
- [x] T30 SendNotify 在限流时将消息置为 retrying 并返回 202。
   - 文件：`internal/service/notify_service_test.go`

**实现任务（单点变更）**
- [x] I31 实现 `RateLimiter`（按 provider 令牌桶，double-check 锁）。
   - 文件：`internal/middleware/rate_limiter.go`
- [x] I32 将限流检查接入 `SendNotify`（在熔断检查后）。
   - 文件：`internal/service/notify_service.go`
- [x] I33 配置加载 rate_limit。
   - 文件：`internal/config/config.go`

**验收清单**
- [x] A14 触发限流时进入 retrying 队列。
- [x] A15 返回 202，告知已接收。

---

## US5：熔断保护（按 provider）

> **前置依赖：** US0（基础设施）、US1（消息持久化）、US2（错误分类）

**测试任务（TDD：红→绿→重构）**
- [x] T31 CircuitBreaker 失败率达到阈值后进入 OPEN。
   - 文件：`internal/middleware/circuit_breaker_test.go`
- [x] T32 最小请求数未达到不触发熔断。
   - 文件：`internal/middleware/circuit_breaker_test.go`
- [x] T33 OPEN 状态新请求被拒绝并进入 retrying。
   - 文件：`internal/service/notify_service_test.go`
- [x] T34 HALF-OPEN 探测成功后恢复 CLOSED。
   - 文件：`internal/middleware/circuit_breaker_test.go`
- [x] T35 熔断窗口时间到达后自动进入 HALF-OPEN。
   - 文件：`internal/middleware/circuit_breaker_test.go`

**实现任务（单点变更）**
- [x] I34 实现 `CircuitBreaker` 状态机与 `Allow/RecordSuccess/RecordFailure`。
   - 文件：`internal/middleware/circuit_breaker.go`
- [x] I35 在 `SendNotify` 和 Worker 成功/失败时记录熔断状态。
   - 文件：`internal/service/notify_service.go`
   - 文件：`internal/worker/retry_worker.go`
- [x] I36 配置加载 circuit_breaker。
   - 文件：`internal/config/config.go`

**验收清单**
- [x] A16 失败率超阈值触发熔断。
- [x] A17 熔断期间请求进入 retrying。
- [x] A18 探测成功后自动恢复发送。

---

## US6：幂等保证（biz_id 去重）

> **前置依赖：** US0（基础设施）、US1（消息持久化）

**测试任务（TDD：红→绿→重构）**
- [x] T36 同 biz_id + provider 二次请求返回 duplicate。
   - 文件：`internal/service/notify_service_test.go`
- [x] T37 DB 唯一约束违反时返回 duplicate（并查询原记录）。
   - 文件：`internal/repository/message_repo_test.go`

**实现任务（单点变更）**
- [x] I37 在 `MessageRepo.Create` 处理唯一约束错误并转为业务错误。
   - 文件：`internal/repository/message_repo.go`
- [x] I38 在 `SendNotify` 中优先查询幂等记录。
   - 文件：`internal/service/notify_service.go`
- [x] I39 在迁移脚本中添加 `uk_biz_provider` 约束。
   - 文件：`migrations/001_create_messages.sql`

**验收清单**
- [x] A19 同一业务幂等请求只处理一次。
- [x] A20 重复请求返回 original_status。

---

## US7：失败记录可查（dead 消息持久化 + 状态查询）

> **前置依赖：** US0（基础设施）、US1（消息持久化）

**测试任务（TDD：红→绿→重构）**
- [x] T38 不可重试错误（4xx）进入 dead 并保存 last_error。
  - 文件：`internal/service/notify_service_test.go`
- [x] T39 Worker 超时/致命错误标记 dead 并保存原因。
  - 文件：`internal/worker/retry_worker_test.go`
- [x] T40 查询接口 `GET /notify/{id}` 返回消息详情。
  - 文件：`internal/api/handler_test.go`
- [x] T41 `GET /notify/{id}` 在 message_id 不存在时返回 404。
  - 文件：`internal/api/handler_test.go`
- [x] T42 `GET /notify/{id}` 在 message_id 格式非法时返回 400。
  - 文件：`internal/api/handler_test.go`

**实现任务（单点变更）**
- [x] I40 实现 `GET /notify/{message_id}` handler。
   - 文件：`internal/api/handler.go`
- [x] I41 实现 `MessageRepo.FindByMessageID`。
   - 文件：`internal/repository/message_repo.go`
- [x] I42 在 service/worker 更新 dead 状态时写入 `last_error`。
   - 文件：`internal/service/notify_service.go`
   - 文件：`internal/worker/retry_worker.go`

**验收清单**
- [x] A21 dead 记录可查询（包含 provider/原始数据/失败时间/失败原因）。
- [x] A22 日志/数据库能定位失败详情。

---

## 测试工具准备（集成测试前置）

> **前置依赖：** US0（基础设施）

**实现任务（单点变更）**
- [x] I43 实现 mock HTTP server（模拟外部 provider）。
  - 支持配置返回状态码（200/400/500/429）
  - 支持设置延迟和超时
  - 文件：`tests/testutil/mock_provider.go`
- [x] I44 实现测试数据工厂（快速创建 message 记录）。
  - 提供 `NewMessage`、`WithStatus` 等链式方法
  - 文件：`tests/testutil/factory.go`
- [x] I45 实现测试数据库初始化助手。
  - 自动运行迁移脚本
  - 提供 `CleanupDatabase` 清理方法
  - 文件：`tests/testutil/database.go`

**验收清单**
- [x] A23 集成测试可使用 mock provider 模拟各种场景。
- [x] A24 测试数据准备和清理自动化。

---

## 用户故事整体集成测试（端到端）

> **前置依赖：** 测试工具准备

**测试任务**
- [x] T43 启动服务 + 使用 mock provider（HTTP server）验证:
   - 200/2xx 返回 success。
   - 500 返回 retrying 并被 Worker 重试成功。
   - 400 返回 dead，GET 查询可见。
   - 429 返回 retrying。
   - 幂等请求返回 duplicate。
   - 文件：`tests/integration/notify_flow_test.go`
- [x] T44 限流 + 熔断组合场景：
   - 触发限流进入 retrying；
   - 连续失败触发熔断，后续请求进入 retrying；
   - 文件：`tests/integration/protection_test.go`

**验收清单**
- [x] A25 端到端覆盖 US1~US7 关键路径。
- [x] A26 无需手工修改数据库即可完成校验。

---

## 性能基准测试（可选）

> **前置依赖：** US0-US7 全部完成

**测试任务**
- [x] B01 API 接收性能：单实例 QPS 上限。
  - 使用 `go test -bench` 测试 `/notify` 接口
  - 验证是否达到预估的 1000+ QPS
  - 文件：`tests/benchmark/api_bench_test.go`
- [x] B02 Worker 处理性能：补偿吞吐量。
  - 测试 Worker 批量处理能力
  - 验证是否达到预估的 90 条/s
  - 文件：`tests/benchmark/worker_bench_test.go`
- [x] B03 HTTP 连接池复用率测试。
  - 验证连接是否被正确复用
  - 检查连接泄漏
  - 文件：`tests/benchmark/http_client_bench_test.go`

**验收清单**
- [x] A27 性能测试结果符合容量预估（误差 ±20%）。
- [x] A28 无明显的内存泄漏或连接泄漏。

---

## 最终冒烟测试（发布前）

> **前置依赖：** US0-US7 全部完成

**测试任务**
- [x] T45 启动服务并执行：
  - `POST /notify` 成功返回 200/202；
  - `GET /notify/{id}` 返回正确状态；
  - 触发 retrying 后，补偿 Worker 成功将状态推进到 success；
  - 模拟 5xx 后，Worker 最终成功或进入 dead。
  - 文件：`tests/smoke/smoke_test.go`
- [x] T46 针对 2 个 provider 各发送 2 条消息（1 成功 + 1 可重试失败），校验 DB 中 4 条记录状态正确；等待补偿后 4 条均为 success。
  - 文件：`tests/smoke/smoke_test.go`

**验收清单**
- [x] A29 服务可启动、接口可用、核心流程无阻断。
- [x] A30 重试、补偿、熔断/限流路径均至少跑通一次。
- [x] A31 针对 2 个 provider 发送 4 条消息（2 成功 + 2 可重试失败），补偿后 DB 中 4 条均为 success。

---

## 完整性检查（实现视角）

- [x] C01 路由：`POST /notify` 与 `GET /notify/{message_id}` 已覆盖。
- [x] C02 数据：messages 表、索引、唯一约束、JSONB payload 有落地位置。
- [x] C03 状态：pending/sending/success/retrying/dead 的流转均有测试与实现任务。
- [x] C04 可靠性：同步重试 + 异步补偿 + 最大补偿时间均覆盖。
- [x] C05 保护：限流与熔断均有组件、配置与接入点。
- [x] C06 幂等：业务幂等与 DB 唯一约束双保险。
- [x] C07 可查：死信/失败记录查询路径已覆盖。

---

## 备注
- 若测试目录尚不存在，可新建 `tests/integration/` 与 `tests/smoke/` 以承载端到端测试。
- 测试可先使用 in-memory DB 或 docker 启动 Postgres，细节由实现阶段决定。
