# simple-mq-service 开发文档

## 技术选型

- 语言：Go 1.26。
- HTTP：标准库 `net/http`。
- UI：Go `html/template`，不引入独立前端工程。
- 数据库：PostgreSQL + PGMQ。
- 数据库访问：`database/sql` + pgx stdlib driver。
- 密码：bcrypt 哈希。
- 会话：服务端 session 表 + HMAC 签名 cookie。

## 目录结构

- `cmd/server`：启动入口。
- `internal/config`：`.env` 和环境变量配置。
- `internal/db`：连接池、自动迁移、PGMQ 检查。
- `internal/auth`：注册、登录、退出、session。
- `internal/tenant`：租户解析和底层 PGMQ 队列名生成。
- `internal/queue`：队列、topic、消息业务逻辑。
- `internal/http/public`：公网 UI 和公网 JSON API。
- `internal/http/internalapi`：内网 JSON API。
- `internal/http/respond`：统一 JSON 响应和错误响应。
- `migrations`：可审计 SQL 初始化文件。
- `docs`：产品、开发和用户文档。

## 配置

服务从 `.env` 和系统环境变量读取配置，系统环境变量优先级更高。

必填：

- `pg_host`
- `pg_port`
- `pg_user`
- `pg_password`
- `pg_database`
- `invite_code`
- `session_secret`

可选：

- `pg_sslmode`，默认 `disable`。
- `public_addr`，默认 `:8080`。
- `internal_addr`，默认 `127.0.0.1:8081`。
- `cookie_secure`，默认 `false`。
- `auto_migrate`，默认 `true`。

## 数据表

- `tenants`：租户。
- `users`：用户账号、密码哈希、所属租户。
- `sessions`：登录会话。
- `queues`：业务队列元数据和底层 PGMQ 队列名。
- `topics`：topic 元数据。
- `topic_bindings`：topic 到队列绑定关系。

## 队列命名

用户输入的队列名必须符合 `[a-zA-Z0-9_-]`，长度限制为 1 到 28。底层 PGMQ 队列名格式为：

```text
t<tenant_short_id>__<normalized_queue_name>
```

PGMQ 队列名最大长度为 47，因此服务必须在创建队列前验证业务队列名长度。

## HTTP 约定

公网 UI 页面使用 cookie session。公网 JSON API 同样要求登录状态。

内网 API 不做账号密码鉴权，只读取：

- `X-Tenant-ID`
- `X-User-ID`

统一错误格式：

```json
{
  "error": {
    "code": "invalid_request",
    "message": "错误说明"
  }
}
```

## PGMQ 调用

- 创建队列：`pgmq.create(queue_name)`
- 删除队列：`pgmq.drop_queue(queue_name)`
- 发送：`pgmq.send(queue_name, msg, headers, delay)`
- 批量发送：逐条事务发送，保证 headers、group_id 和 topic 路由逻辑一致。
- 读取：`pgmq.read(queue_name, vt, qty)`
- 长轮询：`pgmq.read_with_poll(queue_name, vt, qty, max_poll_seconds, poll_interval_ms)`
- FIFO：`pgmq.read_grouped` / `pgmq.read_grouped_with_poll`
- 删除：`pgmq.delete(queue_name, msg_id)`
- 归档：`pgmq.archive(queue_name, msg_id)`
- 清空：`pgmq.purge_queue(queue_name)`
- 可见性超时：`pgmq.set_vt(queue_name, msg_id, vt)`
- 指标：`pgmq.metrics(queue_name)`

## 实现顺序

1. 文档。
2. Go module、配置、数据库连接、迁移和 PGMQ 检查。
3. 注册、登录、退出和 session。
4. 租户隔离和队列 CRUD。
5. 消息发送、读取、确认删除、归档。
6. 清空、指标、可见性超时。
7. FIFO 和 topic。
8. 公网 UI。
9. 内网 API。
10. 测试。
11. README 和用户手册。

## 测试策略

- 单元测试覆盖配置解析、队列命名、JSON 请求解析、session 签名。
- 业务层测试用 fake repository 覆盖鉴权边界和租户隔离。
- 数据库集成测试留作后续扩展，不要求本地没有 PostgreSQL/PGMQ 时通过。
