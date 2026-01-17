# API 通知系统 - 技术设计文档

## 1. 技术栈总览

| 组件 | 选择 | 说明 |
|------|------|------|
| 语言 | Go 1.21+ | 并发友好、部署简单 |
| HTTP 框架 | Gin | 最流行，性能好，生态丰富 |
| 数据库 | PostgreSQL | 功能丰富，支持 JSONB |
| ORM | GORM | 全功能 ORM，开发效率高 |
| 配置管理 | YAML | 直观易读 |
| 限流 | golang.org/x/time/rate | 官方库，令牌桶算法 |
| 熔断 | 自实现 | 简单状态机 |
| Worker | 内嵌 goroutine | 单进程，持续消费模式 |

### 依赖库

```go
require (
    github.com/gin-gonic/gin v1.9+
    gorm.io/gorm v1.25+
    gorm.io/driver/postgres v1.5+
    golang.org/x/time v0.5+
    gopkg.in/yaml.v3 v3.0+
    github.com/google/uuid v1.6+
)
```

---

## 2. 项目结构

```
notify-service/
├── cmd/
│   └── server/
│       └── main.go                 # 服务入口：启动 API + Worker
├── internal/
│   ├── api/
│   │   ├── handler.go              # HTTP handlers
│   │   ├── request.go              # 请求结构体定义
│   │   └── response.go             # 响应结构体定义
│   ├── service/
│   │   └── notify_service.go       # 核心业务逻辑
│   ├── repository/
│   │   └── message_repo.go         # 消息表数据库操作
│   ├── adapter/
│   │   ├── adapter.go              # 适配器接口定义
│   │   ├── registry.go             # 适配器注册表
│   │   ├── error_classifier.go     # 错误分类器
│   │   ├── ad_system_a.go          # 广告系统 A 适配器
│   │   └── crm_system_b.go         # CRM 系统 B 适配器
│   ├── worker/
│   │   └── retry_worker.go         # 补偿重试 Worker
│   ├── middleware/
│   │   ├── rate_limiter.go         # 限流器（按 provider）
│   │   └── circuit_breaker.go      # 熔断器（按 provider）
│   ├── model/
│   │   ├── message.go              # 消息数据模型
│   │   └── error.go                # 错误模型
│   └── config/
│       └── config.go               # 配置加载
├── configs/
│   └── config.yaml                 # 配置文件
├── migrations/
│   └── 001_create_messages.sql     # 数据库迁移脚本
├── go.mod
├── go.sum
└── README.md
```

### 模块职责

| 模块 | 职责 |
|------|------|
| `cmd/server` | 服务入口，初始化依赖，启动 API 和 Worker |
| `internal/api` | HTTP 层，处理请求/响应，参数校验 |
| `internal/service` | 业务逻辑层，协调各组件完成通知发送 |
| `internal/repository` | 数据访问层，封装数据库操作 |
| `internal/adapter` | 适配器层，负责格式转换和外部 API 调用 |
| `internal/worker` | 后台 Worker，处理补偿重试 |
| `internal/middleware` | 中间件，限流和熔断逻辑 |
| `internal/model` | 数据模型定义 |
| `internal/config` | 配置加载和解析 |

---

## 3. 数据库设计

### 3.1 消息表

```sql
CREATE TABLE messages (
    id              BIGSERIAL PRIMARY KEY,
    message_id      VARCHAR(64) NOT NULL UNIQUE,    -- 系统生成的唯一ID（UUID）
    biz_id          VARCHAR(128) NOT NULL,          -- 业务唯一ID（幂等键，必传）
    provider        VARCHAR(64) NOT NULL,           -- 目标供应商标识
    payload         JSONB NOT NULL,                 -- 原始业务数据
    status          VARCHAR(20) NOT NULL,           -- 消息状态
    retry_count     INT DEFAULT 0,                  -- 已重试次数
    next_retry_at   TIMESTAMP,                      -- 下次重试时间（补偿用）
    last_error      TEXT,                           -- 最后一次错误信息
    created_at      TIMESTAMP DEFAULT NOW(),        -- 创建时间
    updated_at      TIMESTAMP DEFAULT NOW(),        -- 更新时间
    
    -- 幂等约束：同一业务ID + provider 只能有一条记录
    CONSTRAINT uk_biz_provider UNIQUE (biz_id, provider)
);

-- 索引：补偿 Worker 查询用
CREATE INDEX idx_messages_status_next_retry 
ON messages(status, next_retry_at) 
WHERE status = 'retrying';
```

### 3.2 状态枚举

| 状态 | 值 | 说明 |
|------|-----|------|
| pending | `pending` | 已保存，待发送 |
| sending | `sending` | 发送中 |
| success | `success` | 发送成功 |
| retrying | `retrying` | 等待补偿重试 |
| dead | `dead` | 彻底失败，放弃重试 |

### 3.3 索引策略

| 索引 | 用途 | 说明 |
|------|------|------|
| `uk_biz_provider` | 幂等检查 | 唯一约束，保证同一业务不重复 |
| `idx_messages_status_next_retry` | Worker 查询 | 部分索引，只索引 retrying 状态 |

**注意：** 不单独建 `provider` 索引，因为区分度低，收益小于维护成本。

---

## 4. 核心接口设计

### 4.1 适配器接口

```go
// internal/adapter/adapter.go

package adapter

import (
    "context"
    "net/http"
)

// Adapter 外部系统适配器接口
type Adapter interface {
    // Name 返回适配器名称（即 provider 标识）
    Name() string
    
    // Transform 将业务数据转换为 HTTP 请求
    // 返回完整的 *http.Request，包含 URL、Header、Body
    Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error)
    
    // ClassifyError 分类错误，返回错误详情
    // statusCode: HTTP 状态码（网络错误时为 0）
    // responseBody: 外部 API 响应体
    // err: 网络错误信息
    ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail
}
```

### 4.2 适配器注册表

```go
// internal/adapter/registry.go

package adapter

import "sync"

// Registry 适配器注册表
type Registry struct {
    mu       sync.RWMutex
    adapters map[string]Adapter
}

// NewRegistry 创建注册表
func NewRegistry() *Registry {
    return &Registry{
        adapters: make(map[string]Adapter),
    }
}

// Register 注册适配器
func (r *Registry) Register(adapter Adapter) {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.adapters[adapter.Name()] = adapter
}

// Get 获取适配器
func (r *Registry) Get(provider string) Adapter {
    r.mu.RLock()
    defer r.mu.RUnlock()
    return r.adapters[provider]
}

// List 列出所有已注册的 provider
func (r *Registry) List() []string {
    r.mu.RLock()
    defer r.mu.RUnlock()
    names := make([]string, 0, len(r.adapters))
    for name := range r.adapters {
        names = append(names, name)
    }
    return names
}
```

### 4.3 限流器接口

```go
// internal/middleware/rate_limiter.go

package middleware

import (
    "sync"
    "golang.org/x/time/rate"
)

// RateLimiter 按 provider 限流
type RateLimiter struct {
    mu       sync.RWMutex
    limiters map[string]*rate.Limiter
    defaultQPS float64
    config   map[string]float64  // provider -> QPS
}

// NewRateLimiter 创建限流器
func NewRateLimiter(defaultQPS float64, config map[string]float64) *RateLimiter {
    return &RateLimiter{
        limiters:   make(map[string]*rate.Limiter),
        defaultQPS: defaultQPS,
        config:     config,
    }
}

// Allow 检查是否允许请求
func (r *RateLimiter) Allow(provider string) bool {
    limiter := r.getLimiter(provider)
    return limiter.Allow()
}

func (r *RateLimiter) getLimiter(provider string) *rate.Limiter {
    r.mu.RLock()
    limiter, exists := r.limiters[provider]
    r.mu.RUnlock()
    
    if exists {
        return limiter
    }
    
    r.mu.Lock()
    defer r.mu.Unlock()
    
    // Double check
    if limiter, exists = r.limiters[provider]; exists {
        return limiter
    }
    
    qps := r.defaultQPS
    if configQPS, ok := r.config[provider]; ok {
        qps = configQPS
    }
    
    limiter = rate.NewLimiter(rate.Limit(qps), int(qps)) // burst = qps
    r.limiters[provider] = limiter
    return limiter
}
```

### 4.4 熔断器接口

```go
// internal/middleware/circuit_breaker.go

package middleware

import (
    "sync"
    "time"
)

// State 熔断器状态
type State int

const (
    StateClosed   State = iota // 正常
    StateOpen                  // 熔断
    StateHalfOpen              // 半开（探测）
)

// CircuitBreaker 按 provider 熔断
type CircuitBreaker struct {
    mu               sync.RWMutex
    breakers         map[string]*breaker
    failureThreshold float64       // 失败率阈值
    minRequests      int           // 最小请求数
    openDuration     time.Duration // 熔断持续时间
}

type breaker struct {
    state       State
    failures    int
    successes   int
    total       int
    lastFailure time.Time
}

// NewCircuitBreaker 创建熔断器
func NewCircuitBreaker(failureThreshold float64, minRequests int, openDuration time.Duration) *CircuitBreaker {
    return &CircuitBreaker{
        breakers:         make(map[string]*breaker),
        failureThreshold: failureThreshold,
        minRequests:      minRequests,
        openDuration:     openDuration,
    }
}

// Allow 检查是否允许请求
func (cb *CircuitBreaker) Allow(provider string) bool {
    cb.mu.Lock()
    defer cb.mu.Unlock()
    
    b := cb.getBreaker(provider)
    
    switch b.state {
    case StateClosed:
        return true
    case StateOpen:
        // 检查是否可以进入半开状态
        if time.Since(b.lastFailure) > cb.openDuration {
            b.state = StateHalfOpen
            return true
        }
        return false
    case StateHalfOpen:
        return true // 允许探测请求
    }
    return true
}

// RecordSuccess 记录成功
func (cb *CircuitBreaker) RecordSuccess(provider string) {
    cb.mu.Lock()
    defer cb.mu.Unlock()
    
    b := cb.getBreaker(provider)
    b.successes++
    b.total++
    
    if b.state == StateHalfOpen {
        // 半开状态成功，恢复正常
        b.state = StateClosed
        b.failures = 0
        b.successes = 0
        b.total = 0
    }
}

// RecordFailure 记录失败
func (cb *CircuitBreaker) RecordFailure(provider string) {
    cb.mu.Lock()
    defer cb.mu.Unlock()
    
    b := cb.getBreaker(provider)
    b.failures++
    b.total++
    b.lastFailure = time.Now()
    
    if b.state == StateHalfOpen {
        // 半开状态失败，重新熔断
        b.state = StateOpen
        return
    }
    
    // 检查是否需要熔断
    if b.total >= cb.minRequests {
        failureRate := float64(b.failures) / float64(b.total)
        if failureRate >= cb.failureThreshold {
            b.state = StateOpen
        }
    }
}

func (cb *CircuitBreaker) getBreaker(provider string) *breaker {
    if b, exists := cb.breakers[provider]; exists {
        return b
    }
    b := &breaker{state: StateClosed}
    cb.breakers[provider] = b
    return b
}
```

### 4.5 错误分类器

#### 4.5.1 错误分类矩阵

**HTTP 状态码分类：**

| HTTP 状态码 | 分类 | 处理策略 | 是否重试 | 说明 |
|-------------|------|----------|----------|------|
| **2xx** | 成功 | success | - | 正常完成 |
| **408** | 超时 | retrying | ✅ | 请求超时，可能是网络问题 |
| **429** | 限流 | retrying | ✅ | 下游限流，等待后重试 |
| **500** | 服务端错误 | retrying | ✅ | 内部错误，可能临时 |
| **502** | 网关错误 | retrying | ✅ | 网关问题，可能临时 |
| **503** | 服务不可用 | retrying | ✅ | 服务过载/维护 |
| **504** | 网关超时 | retrying | ✅ | 上游超时 |
| **400** | 请求错误 | dead | ❌ | 请求格式/参数错误 |
| **401** | 认证失败 | dead | ❌ | API Key/Token 无效 |
| **403** | 权限不足 | dead | ❌ | 无访问权限 |
| **404** | 资源不存在 | dead | ❌ | URL 错误或资源已删除 |
| **405** | 方法不允许 | dead | ❌ | HTTP 方法错误 |
| **409** | 冲突 | dead | ❌ | 资源状态冲突 |
| **413** | 请求体过大 | dead | ❌ | 数据超过限制 |
| **422** | 参数校验失败 | dead | ❌ | 业务参数不合法 |
| **其他 4xx** | 客户端错误 | dead | ❌ | 默认不重试 |

**网络错误分类：**

| 错误类型 | 处理策略 | 是否重试 | 说明 |
|----------|----------|----------|------|
| 连接超时 | retrying | ✅ | 临时网络问题 |
| 读取超时 | retrying | ✅ | 临时网络问题 |
| DNS 解析失败 | retrying | ✅ | DNS 服务可能临时不可用 |
| 连接被拒绝 | retrying | ✅ | 服务可能正在重启 |
| TLS 握手失败 | dead | ❌ | 通常是配置问题 |
| 证书验证失败 | dead | ❌ | 需要人工检查证书 |

#### 4.5.2 错误模型

```go
// internal/model/error.go

package model

import (
    "fmt"
    "strings"
)

// ErrorCategory 错误分类
type ErrorCategory int

const (
    ErrorCategorySuccess   ErrorCategory = iota // 成功
    ErrorCategoryRetryable                      // 可重试
    ErrorCategoryFatal                          // 不可重试
)

func (c ErrorCategory) String() string {
    switch c {
    case ErrorCategorySuccess:
        return "success"
    case ErrorCategoryRetryable:
        return "retryable"
    case ErrorCategoryFatal:
        return "fatal"
    default:
        return "unknown"
    }
}

// ErrorDetail 错误详情
type ErrorDetail struct {
    Category     ErrorCategory // 错误分类
    StatusCode   int           // HTTP 状态码（网络错误时为 0）
    Message      string        // 错误描述
    ResponseBody string        // 外部 API 响应体（用于排查，截断到 500 字符）
}

// FormatError 格式化错误信息用于存储
func (e *ErrorDetail) FormatError() string {
    var sb strings.Builder
    
    if e.StatusCode > 0 {
        sb.WriteString(fmt.Sprintf("[HTTP %d] ", e.StatusCode))
    }
    
    sb.WriteString(e.Message)
    
    if e.ResponseBody != "" {
        sb.WriteString(" | Response: ")
        sb.WriteString(e.ResponseBody)
    }
    
    return sb.String()
}

// IsSuccess 是否成功
func (e *ErrorDetail) IsSuccess() bool {
    return e.Category == ErrorCategorySuccess
}

// IsRetryable 是否可重试
func (e *ErrorDetail) IsRetryable() bool {
    return e.Category == ErrorCategoryRetryable
}

// IsFatal 是否致命错误（不可重试）
func (e *ErrorDetail) IsFatal() bool {
    return e.Category == ErrorCategoryFatal
}
```

#### 4.5.3 默认错误分类器实现

```go
// internal/adapter/error_classifier.go

package adapter

import (
    "crypto/tls"
    "errors"
    "fmt"
    "net"
    "strings"
)

// DefaultErrorClassifier 默认错误分类器
type DefaultErrorClassifier struct{}

// ClassifyError 分类错误
func (c *DefaultErrorClassifier) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
    // 网络错误分类
    if err != nil {
        return c.classifyNetworkError(err)
    }
    
    // HTTP 状态码分类
    return c.classifyHTTPStatus(statusCode, responseBody)
}

// classifyNetworkError 分类网络错误
func (c *DefaultErrorClassifier) classifyNetworkError(err error) *model.ErrorDetail {
    errMsg := err.Error()
    
    // TLS/证书错误 - 不可重试
    var tlsErr *tls.CertificateVerificationError
    if errors.As(err, &tlsErr) {
        return &model.ErrorDetail{
            Category: model.ErrorCategoryFatal,
            Message:  "TLS certificate verification failed: " + errMsg,
        }
    }
    
    // 证书相关错误关键词
    if strings.Contains(errMsg, "certificate") || strings.Contains(errMsg, "x509") {
        return &model.ErrorDetail{
            Category: model.ErrorCategoryFatal,
            Message:  "Certificate error: " + errMsg,
        }
    }
    
    // 网络超时错误 - 可重试
    var netErr net.Error
    if errors.As(err, &netErr) {
        if netErr.Timeout() {
            return &model.ErrorDetail{
                Category: model.ErrorCategoryRetryable,
                Message:  "Network timeout: " + errMsg,
            }
        }
    }
    
    // DNS 错误 - 可重试
    var dnsErr *net.DNSError
    if errors.As(err, &dnsErr) {
        return &model.ErrorDetail{
            Category: model.ErrorCategoryRetryable,
            Message:  "DNS error: " + errMsg,
        }
    }
    
    // 其他网络操作错误 - 可重试
    var opErr *net.OpError
    if errors.As(err, &opErr) {
        return &model.ErrorDetail{
            Category: model.ErrorCategoryRetryable,
            Message:  "Network error: " + errMsg,
        }
    }
    
    // 其他未知网络错误默认可重试
    return &model.ErrorDetail{
        Category: model.ErrorCategoryRetryable,
        Message:  "Unknown network error: " + errMsg,
    }
}

// classifyHTTPStatus 分类 HTTP 状态码
func (c *DefaultErrorClassifier) classifyHTTPStatus(statusCode int, responseBody []byte) *model.ErrorDetail {
    bodyStr := truncateBody(responseBody, 500) // 截断过长的响应体
    
    switch {
    // 成功
    case statusCode >= 200 && statusCode < 300:
        return &model.ErrorDetail{
            Category:   model.ErrorCategorySuccess,
            StatusCode: statusCode,
        }
    
    // 可重试的状态码
    case statusCode == 408: // Request Timeout
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryRetryable,
            StatusCode:   statusCode,
            Message:      "Request timeout",
            ResponseBody: bodyStr,
        }
    case statusCode == 429: // Too Many Requests
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryRetryable,
            StatusCode:   statusCode,
            Message:      "Rate limited by downstream",
            ResponseBody: bodyStr,
        }
    case statusCode >= 500 && statusCode < 600: // 5xx Server Error
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryRetryable,
            StatusCode:   statusCode,
            Message:      fmt.Sprintf("Server error: HTTP %d", statusCode),
            ResponseBody: bodyStr,
        }
    
    // 不可重试的状态码
    case statusCode == 400:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Bad request - check request format",
            ResponseBody: bodyStr,
        }
    case statusCode == 401:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Unauthorized - check API credentials",
            ResponseBody: bodyStr,
        }
    case statusCode == 403:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Forbidden - insufficient permissions",
            ResponseBody: bodyStr,
        }
    case statusCode == 404:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Not found - check endpoint URL",
            ResponseBody: bodyStr,
        }
    case statusCode == 405:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Method not allowed",
            ResponseBody: bodyStr,
        }
    case statusCode == 409:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Conflict - resource state conflict",
            ResponseBody: bodyStr,
        }
    case statusCode == 413:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Payload too large",
            ResponseBody: bodyStr,
        }
    case statusCode == 422:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      "Validation failed - check request data",
            ResponseBody: bodyStr,
        }
    
    // 其他 4xx 默认不可重试
    case statusCode >= 400 && statusCode < 500:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      fmt.Sprintf("Client error: HTTP %d", statusCode),
            ResponseBody: bodyStr,
        }
    
    // 其他未知状态码
    default:
        return &model.ErrorDetail{
            Category:     model.ErrorCategoryFatal,
            StatusCode:   statusCode,
            Message:      fmt.Sprintf("Unexpected status: HTTP %d", statusCode),
            ResponseBody: bodyStr,
        }
    }
}

// truncateBody 截断响应体
func truncateBody(body []byte, maxLen int) string {
    if len(body) == 0 {
        return ""
    }
    if len(body) <= maxLen {
        return string(body)
    }
    return string(body[:maxLen]) + "...(truncated)"
}
```

#### 4.5.4 适配器使用错误分类器

```go
// internal/adapter/ad_system_a.go

type AdSystemAAdapter struct {
    baseURL    string
    apiKey     string
    classifier *DefaultErrorClassifier
}

func NewAdSystemAAdapter(baseURL, apiKey string) *AdSystemAAdapter {
    return &AdSystemAAdapter{
        baseURL:    baseURL,
        apiKey:     apiKey,
        classifier: &DefaultErrorClassifier{},
    }
}

func (a *AdSystemAAdapter) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
    // 特定 provider 的自定义错误处理逻辑
    // 例如：某些 provider 用 200 + error code 表示业务错误
    if statusCode == 200 && len(responseBody) > 0 {
        // 可以解析 responseBody 检查是否有业务错误码
        // if hasBusinessError(responseBody) { return ... }
    }
    
    // 默认使用通用分类器
    return a.classifier.ClassifyError(statusCode, responseBody, err)
}
```

---

## 5. 核心流程

### 5.1 发送通知流程

```go
// internal/service/notify_service.go

package service

import (
    "context"
    "errors"
    "net/http"
    "time"
    
    "github.com/google/uuid"
)

var (
    ErrProviderNotFound = errors.New("provider not found")
    ErrBizIDRequired    = errors.New("biz_id is required")
)

type NotifyService struct {
    registry       *adapter.Registry
    repo           *repository.MessageRepo
    rateLimiter    *middleware.RateLimiter
    circuitBreaker *middleware.CircuitBreaker
    httpClient     *http.Client
    config         *config.RetryConfig
}

type NotifyRequest struct {
    Provider string                 `json:"provider" binding:"required"`
    BizID    string                 `json:"biz_id" binding:"required"`
    Data     map[string]interface{} `json:"data" binding:"required"`
}

type NotifyResponse struct {
    Status    string `json:"status"`
    MessageID string `json:"message_id"`
    Reason    string `json:"reason,omitempty"`
}

func (s *NotifyService) SendNotify(ctx context.Context, req *NotifyRequest) (*NotifyResponse, error) {
    // 1. 参数校验：biz_id 强制必传
    if req.BizID == "" {
        return nil, ErrBizIDRequired
    }
    
    // 2. 获取适配器
    adp := s.registry.Get(req.Provider)
    if adp == nil {
        return nil, ErrProviderNotFound
    }
    
    // 3. 幂等检查
    existing, err := s.repo.FindByBizIDAndProvider(ctx, req.BizID, req.Provider)
    if err != nil {
        return nil, err
    }
    if existing != nil {
        return &NotifyResponse{
            Status:    "duplicate",
            MessageID: existing.MessageID,
        }, nil
    }
    
    // 4. 持久化消息
    msg := &model.Message{
        MessageID: uuid.NewString(),
        BizID:     req.BizID,
        Provider:  req.Provider,
        Payload:   req.Data,
        Status:    model.StatusPending,
        CreatedAt: time.Now(),
        UpdatedAt: time.Now(),
    }
    if err := s.repo.Create(ctx, msg); err != nil {
        return nil, err
    }
    
    // 5. 检查熔断
    if !s.circuitBreaker.Allow(req.Provider) {
        msg.Status = model.StatusRetrying
        msg.NextRetryAt = timePtr(time.Now().Add(time.Second))
        s.repo.Update(ctx, msg)
        return &NotifyResponse{
            Status:    "retrying",
            MessageID: msg.MessageID,
        }, nil
    }
    
    // 6. 检查限流
    if !s.rateLimiter.Allow(req.Provider) {
        msg.Status = model.StatusRetrying
        msg.NextRetryAt = timePtr(time.Now().Add(time.Second))
        s.repo.Update(ctx, msg)
        return &NotifyResponse{
            Status:    "retrying",
            MessageID: msg.MessageID,
        }, nil
    }
    
    // 7. 同步发送（原地重试）
    msg.Status = model.StatusSending
    s.repo.Update(ctx, msg)
    
    result := s.sendWithRetry(ctx, adp, msg, s.config.MaxImmediateRetries)
    
    // 8. 更新最终状态
    msg.Status = result.Status
    msg.LastError = result.Error
    msg.UpdatedAt = time.Now()
    if result.Status == model.StatusRetrying {
        msg.NextRetryAt = timePtr(time.Now().Add(s.config.BackoffBase))
    }
    s.repo.Update(ctx, msg)
    
    // 9. 记录熔断器状态
    if result.Status == model.StatusSuccess {
        s.circuitBreaker.RecordSuccess(req.Provider)
    } else if result.Status == model.StatusRetrying {
        s.circuitBreaker.RecordFailure(req.Provider)
    }
    
    return &NotifyResponse{
        Status:    string(result.Status),
        MessageID: msg.MessageID,
        Reason:    result.Error,
    }, nil
}

type sendResult struct {
    Status model.MessageStatus
    Error  string
}

func (s *NotifyService) sendWithRetry(ctx context.Context, adp adapter.Adapter, msg *model.Message, maxRetries int) sendResult {
    var lastDetail *model.ErrorDetail
    
    for i := 0; i <= maxRetries; i++ {
        detail := s.doSend(ctx, adp, msg)
        
        // 成功
        if detail.IsSuccess() {
            return sendResult{Status: model.StatusSuccess}
        }
        
        lastDetail = detail
        
        // 致命错误，不重试
        if detail.IsFatal() {
            return sendResult{
                Status: model.StatusDead,
                Error:  detail.FormatError(),
            }
        }
        
        // 可重试，但还有重试机会则继续
        if i < maxRetries {
            continue
        }
    }
    
    // 重试耗尽，进入补偿队列
    return sendResult{
        Status: model.StatusRetrying,
        Error:  lastDetail.FormatError(),
    }
}

func (s *NotifyService) doSend(ctx context.Context, adp adapter.Adapter, msg *model.Message) *model.ErrorDetail {
    // 1. 转换请求
    req, err := adp.Transform(ctx, msg.Payload)
    if err != nil {
        return &model.ErrorDetail{
            Category: model.ErrorCategoryFatal,
            Message:  "Transform failed: " + err.Error(),
        }
    }
    
    // 2. 发送请求
    resp, err := s.httpClient.Do(req)
    if err != nil {
        // 网络错误，使用适配器分类
        return adp.ClassifyError(0, nil, err)
    }
    defer resp.Body.Close()
    
    // 3. 读取响应体（最多 10KB，用于错误排查）
    body, _ := io.ReadAll(io.LimitReader(resp.Body, 10*1024))
    
    // 4. 使用适配器分类错误
    return adp.ClassifyError(resp.StatusCode, body, nil)
}

func timePtr(t time.Time) *time.Time {
    return &t
}

// formatError 保留用于向后兼容（实际使用 ErrorDetail.FormatError）
func formatError(statusCode int, err error) string {
    if err != nil {
        return err.Error()
    }
    return fmt.Sprintf("HTTP %d", statusCode)
}
```

### 5.2 补偿 Worker 流程（持续消费模式）

```go
// internal/worker/retry_worker.go

package worker

import (
    "context"
    "log"
    "sync"
    "time"
)

type RetryWorker struct {
    repo           *repository.MessageRepo
    registry       *adapter.Registry
    circuitBreaker *middleware.CircuitBreaker
    httpClient     *http.Client
    config         *config.RetryConfig
    
    batchSize   int
    concurrency int
}

func NewRetryWorker(
    repo *repository.MessageRepo,
    registry *adapter.Registry,
    circuitBreaker *middleware.CircuitBreaker,
    httpClient *http.Client,
    config *config.RetryConfig,
) *RetryWorker {
    return &RetryWorker{
        repo:           repo,
        registry:       registry,
        circuitBreaker: circuitBreaker,
        httpClient:     httpClient,
        config:         config,
        batchSize:      100,
        concurrency:    10,
    }
}

// Run 启动 Worker（持续消费模式）
func (w *RetryWorker) Run(ctx context.Context) {
    log.Println("RetryWorker started")
    
    for {
        select {
        case <-ctx.Done():
            log.Println("RetryWorker stopped")
            return
        default:
            count := w.processBatch(ctx)
            if count == 0 {
                // 无数据时休眠，避免空转
                time.Sleep(time.Second)
            }
            // 有数据时立即处理下一批，不休眠
        }
    }
}

func (w *RetryWorker) processBatch(ctx context.Context) int {
    // 查询待重试的消息
    messages, err := w.repo.FindRetryable(ctx, time.Now(), w.batchSize)
    if err != nil {
        log.Printf("FindRetryable error: %v", err)
        return 0
    }
    
    if len(messages) == 0 {
        return 0
    }
    
    // 并发处理
    var wg sync.WaitGroup
    sem := make(chan struct{}, w.concurrency)
    
    for _, msg := range messages {
        wg.Add(1)
        sem <- struct{}{} // 获取信号量
        
        go func(m *model.Message) {
            defer wg.Done()
            defer func() { <-sem }() // 释放信号量
            
            w.processOne(ctx, m)
        }(msg)
    }
    
    wg.Wait()
    return len(messages)
}

func (w *RetryWorker) processOne(ctx context.Context, msg *model.Message) {
    // 检查是否超过最大补偿时间
    if time.Since(msg.CreatedAt) > w.config.MaxCompensationTime {
        msg.Status = model.StatusDead
        msg.LastError = "exceeded max compensation time"
        msg.UpdatedAt = time.Now()
        w.repo.Update(ctx, msg)
        log.Printf("Message %s marked as dead: exceeded max time", msg.MessageID)
        return
    }
    
    // 检查熔断
    if !w.circuitBreaker.Allow(msg.Provider) {
        // 熔断中，跳过，等下一轮
        return
    }
    
    // 获取适配器
    adp := w.registry.Get(msg.Provider)
    if adp == nil {
        msg.Status = model.StatusDead
        msg.LastError = "provider not found"
        msg.UpdatedAt = time.Now()
        w.repo.Update(ctx, msg)
        return
    }
    
    // 执行发送
    detail := w.doSend(ctx, adp, msg)
    
    if detail.IsSuccess() {
        // 成功
        msg.Status = model.StatusSuccess
        msg.UpdatedAt = time.Now()
        w.repo.Update(ctx, msg)
        w.circuitBreaker.RecordSuccess(msg.Provider)
        log.Printf("Message %s sent successfully", msg.MessageID)
        return
    }
    
    // 失败，记录熔断器
    w.circuitBreaker.RecordFailure(msg.Provider)
    
    // 致命错误，不重试
    if detail.IsFatal() {
        msg.Status = model.StatusDead
        msg.LastError = detail.FormatError()
        msg.UpdatedAt = time.Now()
        w.repo.Update(ctx, msg)
        log.Printf("Message %s marked as dead: %s", msg.MessageID, detail.Message)
        return
    }
    
    // 可重试错误，更新重试信息
    msg.RetryCount++
    msg.LastError = detail.FormatError()
    msg.NextRetryAt = timePtr(w.calcNextRetryTime(msg.RetryCount))
    msg.UpdatedAt = time.Now()
    w.repo.Update(ctx, msg)
    log.Printf("Message %s will retry at %v (attempt %d): %s", 
        msg.MessageID, msg.NextRetryAt, msg.RetryCount, detail.Message)
}

// calcNextRetryTime 计算下次重试时间（指数退避）
func (w *RetryWorker) calcNextRetryTime(retryCount int) time.Time {
    // 指数退避：base * 2^retryCount
    // 例如 base=1s: 1s, 2s, 4s, 8s, 16s...
    backoff := w.config.BackoffBase * time.Duration(1<<retryCount)
    
    // 设置上限，避免等待过长
    maxBackoff := time.Minute
    if backoff > maxBackoff {
        backoff = maxBackoff
    }
    
    return time.Now().Add(backoff)
}

func (w *RetryWorker) doSend(ctx context.Context, adp adapter.Adapter, msg *model.Message) *model.ErrorDetail {
    // 1. 转换请求
    req, err := adp.Transform(ctx, msg.Payload)
    if err != nil {
        return &model.ErrorDetail{
            Category: model.ErrorCategoryFatal,
            Message:  "Transform failed: " + err.Error(),
        }
    }
    
    // 2. 发送请求
    resp, err := w.httpClient.Do(req)
    if err != nil {
        // 网络错误，使用适配器分类
        return adp.ClassifyError(0, nil, err)
    }
    defer resp.Body.Close()
    
    // 3. 读取响应体
    body, _ := io.ReadAll(io.LimitReader(resp.Body, 10*1024))
    
    // 4. 使用适配器分类错误
    return adp.ClassifyError(resp.StatusCode, body, nil)
}
```

---

## 6. 配置设计

### 6.1 配置文件结构

```yaml
# configs/config.yaml

server:
  port: 8080
  read_timeout: 30s
  write_timeout: 30s

database:
  host: localhost
  port: 5432
  user: postgres
  password: postgres
  dbname: notify_service
  max_open_conns: 25
  max_idle_conns: 5

http_client:
  timeout: 3s                     # 请求总超时
  dial_timeout: 5s                # 连接建立超时
  max_idle_conns: 25              # 总最大空闲连接
  max_idle_conns_per_host: 5      # 每个 host 最大空闲连接
  max_conns_per_host: 5           # 每个 host 最大连接（限制并发）
  idle_conn_timeout: 90s          # 空闲连接超时

retry:
  max_immediate_retries: 3      # 原地重试次数
  max_compensation_time: 10m    # 最大补偿时间
  backoff_base: 1s              # 退避基数

worker:
  batch_size: 100               # 每批处理数量
  concurrency: 10               # 并发度

rate_limit:
  default_qps: 100              # 默认 QPS
  providers:                    # 按 provider 配置
    ad-system-a: 50
    crm-system-b: 30

circuit_breaker:
  failure_threshold: 0.5        # 失败率阈值（50%）
  min_requests: 10              # 最小请求数
  open_duration: 30s            # 熔断持续时间
```

### 6.2 配置结构体

```go
// internal/config/config.go

package config

import (
    "os"
    "time"
    
    "gopkg.in/yaml.v3"
)

type Config struct {
    Server         ServerConfig         `yaml:"server"`
    Database       DatabaseConfig       `yaml:"database"`
    HTTPClient     HTTPClientConfig     `yaml:"http_client"`
    Retry          RetryConfig          `yaml:"retry"`
    Worker         WorkerConfig         `yaml:"worker"`
    RateLimit      RateLimitConfig      `yaml:"rate_limit"`
    CircuitBreaker CircuitBreakerConfig `yaml:"circuit_breaker"`
}

type ServerConfig struct {
    Port         int           `yaml:"port"`
    ReadTimeout  time.Duration `yaml:"read_timeout"`
    WriteTimeout time.Duration `yaml:"write_timeout"`
}

type DatabaseConfig struct {
    Host         string `yaml:"host"`
    Port         int    `yaml:"port"`
    User         string `yaml:"user"`
    Password     string `yaml:"password"`
    DBName       string `yaml:"dbname"`
    MaxOpenConns int    `yaml:"max_open_conns"`
    MaxIdleConns int    `yaml:"max_idle_conns"`
}

type HTTPClientConfig struct {
    Timeout             time.Duration `yaml:"timeout"`               // 请求总超时
    DialTimeout         time.Duration `yaml:"dial_timeout"`          // 连接建立超时
    MaxIdleConns        int           `yaml:"max_idle_conns"`        // 总最大空闲连接
    MaxIdleConnsPerHost int           `yaml:"max_idle_conns_per_host"` // 每个 host 最大空闲连接
    MaxConnsPerHost     int           `yaml:"max_conns_per_host"`    // 每个 host 最大连接
    IdleConnTimeout     time.Duration `yaml:"idle_conn_timeout"`     // 空闲连接超时
}

type RetryConfig struct {
    MaxImmediateRetries   int           `yaml:"max_immediate_retries"`
    MaxCompensationTime   time.Duration `yaml:"max_compensation_time"`
    BackoffBase           time.Duration `yaml:"backoff_base"`
}

type WorkerConfig struct {
    BatchSize   int `yaml:"batch_size"`
    Concurrency int `yaml:"concurrency"`
}

type RateLimitConfig struct {
    DefaultQPS float64            `yaml:"default_qps"`
    Providers  map[string]float64 `yaml:"providers"`
}

type CircuitBreakerConfig struct {
    FailureThreshold float64       `yaml:"failure_threshold"`
    MinRequests      int           `yaml:"min_requests"`
    OpenDuration     time.Duration `yaml:"open_duration"`
}

// Load 从文件加载配置
func Load(path string) (*Config, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, err
    }
    
    var cfg Config
    if err := yaml.Unmarshal(data, &cfg); err != nil {
        return nil, err
    }
    
    return &cfg, nil
}
```

---

## 7. 关键设计决策记录

| 决策点 | 选择 | 原因 |
|--------|------|------|
| provider 索引 | 不单独建索引 | 区分度低，收益小于维护成本 |
| biz_id 校验 | 强制必传 | 幂等是核心承诺，必须保证 |
| Worker 模式 | 持续消费 + 批内并发 | 无积压时低消耗，有积压时全速处理 |
| 限流目的 | 保护下游 | 触发时保存消息进入补偿队列 |
| 熔断目的 | 保护下游 | 触发时保存消息进入补偿队列 |
| 429 处理 | 进入补偿队列 | 429 是临时限制，等待后可能成功 |
| 状态机简化 | 合并为 retrying | 减少状态数量，处理逻辑统一 |
| 错误分类器 | 细粒度 HTTP 状态码分类 | 区分可重试和不可重试错误，提高重试效率 |
| 网络错误处理 | 区分证书错误和连接错误 | 证书错误不重试，连接错误可重试 |
| 响应体记录 | 截断保存（最多 500 字符） | 便于排查问题，避免存储过大 |

---

## 8. 适配器示例

### 8.1 广告系统 A 适配器

```go
// internal/adapter/ad_system_a.go

package adapter

import (
    "bytes"
    "context"
    "encoding/json"
    "net/http"
)

type AdSystemAAdapter struct {
    baseURL string
    apiKey  string
}

func NewAdSystemAAdapter(baseURL, apiKey string) *AdSystemAAdapter {
    return &AdSystemAAdapter{
        baseURL: baseURL,
        apiKey:  apiKey,
    }
}

func (a *AdSystemAAdapter) Name() string {
    return "ad-system-a"
}

func (a *AdSystemAAdapter) Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error) {
    // 转换为目标格式
    payload := map[string]interface{}{
        "user_id": data["user_id"],
        "event":   data["event"],
    }
    
    body, err := json.Marshal(payload)
    if err != nil {
        return nil, err
    }
    
    req, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/callback", bytes.NewReader(body))
    if err != nil {
        return nil, err
    }
    
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("X-API-Key", a.apiKey)
    
    return req, nil
}

func (a *AdSystemAAdapter) IsRetryable(statusCode int, err error) bool {
    // 网络错误：重试
    if err != nil {
        return true
    }
    
    // 5xx 服务端错误：重试
    if statusCode >= 500 && statusCode < 600 {
        return true
    }
    
    // 429 限流：重试
    if statusCode == 429 {
        return true
    }
    
    // 其他（4xx）：不重试
    return false
}
```

---

## 9. 启动入口

```go
// cmd/server/main.go

package main

import (
    "context"
    "fmt"
    "log"
    "net"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"
    
    "github.com/gin-gonic/gin"
    "gorm.io/driver/postgres"
    "gorm.io/gorm"
)

func main() {
    // 1. 加载配置
    cfg, err := config.Load("configs/config.yaml")
    if err != nil {
        log.Fatalf("Failed to load config: %v", err)
    }
    
    // 2. 初始化数据库
    dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
        cfg.Database.Host, cfg.Database.Port, cfg.Database.User, 
        cfg.Database.Password, cfg.Database.DBName)
    db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
    if err != nil {
        log.Fatalf("Failed to connect database: %v", err)
    }
    
    // 3. 初始化组件
    repo := repository.NewMessageRepo(db)
    registry := adapter.NewRegistry()
    rateLimiter := middleware.NewRateLimiter(cfg.RateLimit.DefaultQPS, cfg.RateLimit.Providers)
    circuitBreaker := middleware.NewCircuitBreaker(
        cfg.CircuitBreaker.FailureThreshold,
        cfg.CircuitBreaker.MinRequests,
        cfg.CircuitBreaker.OpenDuration,
    )
    httpClient := newHTTPClient(&cfg.HTTPClient)
    
    // 4. 注册适配器
    registry.Register(adapter.NewAdSystemAAdapter("https://ad-system-a.com", "api-key-a"))
    registry.Register(adapter.NewCRMSystemBAdapter("https://crm-b.com", "api-key-b"))
    
    // 5. 初始化服务
    notifyService := service.NewNotifyService(registry, repo, rateLimiter, circuitBreaker, httpClient, &cfg.Retry)
    
    // 6. 初始化 Handler
    handler := api.NewHandler(notifyService)
    
    // 7. 配置路由
    r := gin.Default()
    r.POST("/notify", handler.SendNotify)
    r.GET("/notify/:message_id", handler.GetStatus)
    
    // 8. 启动 Worker
    worker := worker.NewRetryWorker(repo, registry, circuitBreaker, httpClient, &cfg.Retry)
    ctx, cancel := context.WithCancel(context.Background())
    go worker.Run(ctx)
    
    // 9. 启动 HTTP 服务
    srv := &http.Server{
        Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
        Handler:      r,
        ReadTimeout:  cfg.Server.ReadTimeout,
        WriteTimeout: cfg.Server.WriteTimeout,
    }
    
    go func() {
        log.Printf("Server starting on port %d", cfg.Server.Port)
        if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatalf("Server error: %v", err)
        }
    }()
    
    // 10. 优雅关闭
    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
    
    log.Println("Shutting down...")
    cancel() // 停止 Worker
    
    shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer shutdownCancel()
    if err := srv.Shutdown(shutdownCtx); err != nil {
        log.Printf("Server shutdown error: %v", err)
    }
    
    log.Println("Server stopped")
}

// newHTTPClient 创建配置好的 HTTP Client
func newHTTPClient(cfg *config.HTTPClientConfig) *http.Client {
    transport := &http.Transport{
        DialContext: (&net.Dialer{
            Timeout:   cfg.DialTimeout,       // 连接超时
            KeepAlive: 30 * time.Second,      // TCP Keep-Alive
        }).DialContext,
        MaxIdleConns:          cfg.MaxIdleConns,
        MaxIdleConnsPerHost:   cfg.MaxIdleConnsPerHost,
        MaxConnsPerHost:       cfg.MaxConnsPerHost,
        IdleConnTimeout:       cfg.IdleConnTimeout,
        TLSHandshakeTimeout:   10 * time.Second,
        ExpectContinueTimeout: 1 * time.Second,
    }
    
    return &http.Client{
        Transport: transport,
        Timeout:   cfg.Timeout,  // 请求总超时
    }
}
```

---

## 10. 性能与容量预估

### 10.1 业务场景假设

| 维度 | 值 |
|------|-----|
| 日消息量 | 1 万条 |
| 峰值 QPS | 10 |
| 平均响应时间 | 50-100ms |
| Provider 数量 | 3-5 个 |
| 外部系统限制 | 无 |

### 10.2 并发连接数计算

```
理论并发数 = QPS × 平均响应时间
          = 10 × 0.1s
          = 1 个并发连接

实际配置 = 理论值 × 重试系数 × 突发系数 × 安全余量
        = 1 × 3 × 2 × 1.5
        ≈ 10 个并发连接
```

**分配策略：**
- 假设 5 个 provider
- 每个 provider: 10 / 5 = 2 个并发连接
- 考虑余量，配置为 **5 个并发连接/provider**

### 10.3 HTTP Client 参数推导

| 参数 | 计算公式 | 值 | 说明 |
|------|----------|-----|------|
| `MaxConnsPerHost` | 并发数 / provider 数 | **5** | 每个外部系统最多 5 个并发连接 |
| `MaxIdleConnsPerHost` | = MaxConnsPerHost | **5** | 保持与最大连接数一致，避免频繁建连 |
| `MaxIdleConns` | MaxIdleConnsPerHost × provider 数 | **25** | 5 个 provider × 5 = 25 |
| `IdleConnTimeout` | - | **90s** | 空闲连接保持时间，平衡复用和资源 |
| `Timeout` | 响应时间 × 3 | **3s** | 请求总超时（含重试时间） |
| `DialTimeout` | - | **5s** | 建立连接超时 |

### 10.4 Worker 处理能力验证

```
Worker 并发度 = 10
单条消息处理时间 = 外部调用(100ms) + DB 操作(10ms) = 110ms

Worker 理论吞吐量 = 并发度 / 处理时间
                = 10 / 0.11s
                ≈ 90 条/秒

峰值 QPS = 10
余量 = 90 / 10 = 9 倍
```

**结论：** 10 并发的 Worker 可以轻松处理 10 QPS，还有 **9 倍余量**。

### 10.5 系统性能边界

| 指标 | 当前配置能力 | 理论上限 | 实际瓶颈 |
|------|-------------|----------|----------|
| API 接收 | 无限制 | ~1000+ QPS | Gin 框架性能足够 |
| 首次发送 | 5 × 5 = 25 | 25 QPS | 受连接池限制 |
| Worker 补偿 | 10 并发 | ~90 条/s | 受并发度限制 |
| **整体瓶颈** | **外部 API** | **10 QPS** | **受外部响应时间限制** |

### 10.6 资源消耗预估

#### 内存占用

| 组件 | 单位消耗 | 数量 | 总消耗 |
|------|----------|------|--------|
| HTTP 连接 | ~10KB/连接 | 25 | ~250KB |
| Worker goroutine | ~2KB/个 | 10 | ~20KB |
| 消息对象 | ~1KB/条 | 100（缓存） | ~100KB |
| GORM 连接池 | ~5MB | 1 | ~5MB |
| **总计** | - | - | **< 10MB** |

#### 数据库连接

```yaml
database:
  max_open_conns: 25    # 最大连接数
  max_idle_conns: 5     # 空闲连接数
```

**说明：**
- API 层并发请求峰值约 10，每个请求 1-2 个 DB 操作
- Worker 10 并发，每个 goroutine 1 个 DB 操作
- 总需求约 20-25 个连接

### 10.7 扩展路线图

当流量增长时，按以下顺序调整：

| 目标 QPS | 调整策略 | 配置变更 |
|----------|----------|----------|
| **50 QPS** | 增加连接池 | `max_conns_per_host: 10`<br>`concurrency: 20` |
| **100 QPS** | 增加 Worker 并发 | `concurrency: 30`<br>`max_conns_per_host: 20` |
| **500 QPS** | 多实例部署 | 2-3 实例 + 负载均衡<br>需要分布式锁（Worker） |
| **1000+ QPS** | 架构升级 | 引入消息队列（RocketMQ/Kafka）<br>异步解耦 |

### 10.8 性能优化建议

#### 短期优化（不改架构）

1. **启用 HTTP/2**（如果外部系统支持）
   ```go
   transport.ForceAttemptHTTP2 = true
   ```

2. **数据库连接池调优**
   ```yaml
   database:
     max_open_conns: 50
     max_idle_conns: 10
   ```

3. **批量更新消息状态**（减少 DB 往返）

#### 长期演进（架构升级）

1. **引入消息队列**
   - API 快速返回，消息入队
   - Worker 从队列消费
   - 提升吞吐 10-100 倍

2. **读写分离**
   - 写入主库
   - 查询从从库
   - 降低主库压力

3. **缓存层**
   - Provider 配置缓存（Redis）
   - 适配器对象池复用
   - 减少重复初始化

---

## 11. 相关文档

- [产品需求文档 (PRD)](prd.md)
- [原始需求](topic.md)

