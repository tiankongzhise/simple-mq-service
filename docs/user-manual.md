# simple-mq-service 用户手册

## 1. 服务说明

simple-mq-service 是一个基于 PostgreSQL PGMQ 的消息队列代理服务。你可以通过公网 UI 管理队列和消息，也可以让业务服务通过内网 API 发送和消费消息。

服务不负责前置网关鉴权。内网 API 默认只相信网关注入的身份请求头：

- `X-Tenant-ID`
- `X-User-ID`

优先使用 `X-Tenant-ID`。如果只传 `X-User-ID`，服务会通过用户表查出该用户所属租户。

## 2. 准备 PostgreSQL 和 PGMQ

你需要先准备一个 PostgreSQL 数据库，并安装 PGMQ 扩展。服务启动时会检查：

- 是否存在 `pgmq` schema。
- 是否存在 `pgmq.create`、`pgmq.send`、`pgmq.read`、`pgmq.read_with_poll`、`pgmq.read_grouped`、`pgmq.delete`、`pgmq.archive`、`pgmq.metrics` 等函数。

如果检查失败，服务会启动失败并在日志中说明缺少的 schema 或函数。

应用自身表结构可由服务自动创建，也可以参考：

```text
migrations/001_init.sql
```

## 3. 配置服务

在项目根目录复制 `.env.example`：

```powershell
Copy-Item .env.example .env
```

按实际环境修改：

```env
pg_host=127.0.0.1
pg_port=5432
pg_user=postgres
pg_password=postgres
pg_database=simple_mq
pg_sslmode=disable

invite_code=your-register-invite-code
session_secret=replace-with-at-least-32-characters

public_addr=:8080
internal_addr=127.0.0.1:8081
cookie_secure=false
auto_migrate=true
```

配置说明：

- `pg_host`：PostgreSQL 地址。
- `pg_port`：PostgreSQL 端口。
- `pg_user`：数据库用户名。
- `pg_password`：数据库密码。
- `pg_database`：数据库名。
- `pg_sslmode`：PostgreSQL SSL 模式，开发环境通常为 `disable`。
- `invite_code`：注册邀请码，注册时必须输入一致。
- `session_secret`：session cookie 签名密钥，至少 32 个字符。
- `public_addr`：公网 UI 和公网 API 监听地址。
- `internal_addr`：内网 API 监听地址。
- `cookie_secure`：HTTPS 环境建议设置为 `true`。
- `auto_migrate`：是否启动时自动创建应用表。

## 4. 启动服务

安装依赖并启动：

```powershell
go mod tidy
go run ./cmd/server
```

启动成功后会看到两个监听地址：

```text
public server started
internal server started
```

默认访问：

- 公网 UI：`http://localhost:8080`
- 内网 API：`http://127.0.0.1:8081`

## 5. 使用公网 UI

打开：

```text
http://localhost:8080
```

### 注册

1. 点击注册。
2. 输入邮箱、密码和邀请码。
3. 邀请码必须等于 `.env` 中的 `invite_code`。
4. 注册成功后回到登录页。

每个注册用户会自动拥有一个独立租户。队列、topic 和消息都按租户隔离。

### 登录

输入注册邮箱和密码登录。登录后进入管理台。

### 创建队列

在左侧“队列”区域输入：

- 队列名，例如 `orders`。
- 描述，例如 `订单异步任务`。

队列名只能包含字母、数字、下划线和中划线，长度为 1 到 28。用户看到的是业务队列名，服务会自动生成底层 PGMQ 队列名。

### 发送消息

在“消息操作”区域选择队列，填写：

- `Body JSON`：消息内容，必须是合法 JSON。
- `Headers JSON`：消息头，必须是合法 JSON，留 `{}` 即可。
- `延迟秒数`：大于 0 时消息延迟可见。
- `分组 ID`：需要 FIFO 分组时填写。

点击“发送到队列”即可投递。

### 读取消息

选择队列后可以使用：

- 读取：立即拉取可见消息。
- 长轮询：没有消息时等待一段时间。
- FIFO 读取：按 PGMQ 分组读取，适合同组顺序处理。
- FIFO 长轮询：分组读取 + 等待。

读取后，消息会在可见性秒数内对其他消费者不可见。处理成功后应删除或归档。

### 删除、归档和调整可见性

在“运维”区域输入消息 ID：

- 删除：永久删除消息，表示处理成功。
- 归档：移入 PGMQ archive，保留历史。
- 调整可见性：设置新的不可见秒数。

### 指标和清空

- 查看指标：显示队列长度、可见消息数、历史消息总数和消息年龄。
- 清空队列：调用 PGMQ 清空当前队列。这个操作不可逆，请谨慎使用。

### Topic 路由

1. 在左侧创建 topic，例如 `order-events`。
2. 在“Topic 绑定”区域选择 topic 和队列，点击“绑定选中队列”。
3. 在“消息操作”区域填写消息，点击“发送到 Topic”。
4. 服务会把同一条消息投递到该 topic 绑定的所有队列。

首版 topic 只支持显式绑定，不支持通配符或复杂规则。

## 6. 使用内网 API

内网 API 默认地址：

```text
http://127.0.0.1:8081
```

所有请求必须带身份头之一：

```http
X-Tenant-ID: <tenant-id>
```

或：

```http
X-User-ID: <user-id>
```

推荐由前置鉴权网关注入 `X-Tenant-ID`。

### 创建队列

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"name":"orders","description":"订单任务"}'
```

### 查询队列

```powershell
Invoke-RestMethod `
  -Method Get `
  -Uri http://127.0.0.1:8081/v1/queues `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" }
```

### 发送消息

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/messages `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"body":{"order_id":"A1001"},"headers":{},"delay_seconds":0}'
```

### 批量发送

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/messages/batch `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"messages":[{"body":{"id":1}},{"body":{"id":2}}]}'
```

### FIFO 分组发送

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/messages `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"body":{"step":"paid"},"group_id":"order-A1001"}'
```

服务会把 `group_id` 写入 PGMQ header `x-pgmq-group`。

### 读取消息

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/read `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"visibility_timeout":30,"qty":5}'
```

### 长轮询读取

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/read/poll `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"visibility_timeout":30,"qty":5,"max_poll_seconds":10,"poll_interval_ms":200}'
```

### FIFO 读取

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/read/grouped `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"visibility_timeout":30,"qty":5}'
```

### 删除消息

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/messages/123/delete `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" }
```

### 归档消息

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/messages/123/archive `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" }
```

### 调整可见性超时

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/messages/123/visibility `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"visibility_timeout":60}'
```

### 查看指标

```powershell
Invoke-RestMethod `
  -Method Get `
  -Uri http://127.0.0.1:8081/v1/queues/orders/metrics `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" }
```

### 清空队列

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/queues/orders/purge `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" }
```

### Topic 创建、绑定和发送

创建 topic：

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/topics `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"name":"order-events","description":"订单事件"}'
```

绑定队列：

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/topics/order-events/bindings `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"queue_name":"orders"}'
```

发送到 topic：

```powershell
Invoke-RestMethod `
  -Method Post `
  -Uri http://127.0.0.1:8081/v1/topics/order-events/messages `
  -Headers @{ "X-Tenant-ID" = "<tenant-id>" } `
  -ContentType "application/json" `
  -Body '{"body":{"event":"created","order_id":"A1001"}}'
```

## 7. 错误格式

所有 JSON API 错误格式一致：

```json
{
  "error": {
    "code": "invalid_request",
    "message": "错误说明"
  }
}
```

常见错误：

- `missing_identity`：内网 API 没有身份请求头。
- `unauthenticated`：公网 API 未登录或 session 无效。
- `invalid_invite`：注册邀请码错误。
- `queue_not_found`：队列不存在或不属于当前租户。
- `topic_not_found`：topic 不存在或不属于当前租户。
- `invalid_json`：请求体 JSON 无效或字段不符合要求。

## 8. 常见问题

### 服务启动时报 PGMQ 不可用

确认 PostgreSQL 中已安装 PGMQ，并且当前 `pg_database` 指向的数据库能访问 `pgmq` schema。

### 注册被拒绝

检查 UI 中输入的邀请码是否和 `.env` 中的 `invite_code` 完全一致。

### 内网 API 返回 401

检查前置网关是否注入了 `X-Tenant-ID` 或 `X-User-ID`。建议生产环境统一注入 `X-Tenant-ID`。

### 读取后消息消失了但没有处理完成

消息只是进入不可见期。等待可见性超时结束后，消息会重新可见。也可以通过可见性接口调整超时。

### 什么时候删除，什么时候归档

- 删除：不需要保留处理历史时使用。
- 归档：希望保留历史以便审计或排查时使用。

### Topic 发送失败

确认 topic 至少绑定了一个队列。没有绑定队列时，服务会返回 `no_topic_bindings`。
