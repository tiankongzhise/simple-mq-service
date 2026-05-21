# simple-mq-service

simple-mq-service 是一个 Go 编写的轻量级消息队列代理中转服务，底层使用 PostgreSQL PGMQ。它提供两套接口：

- 公网管理端：Web UI + JSON API，支持账号密码注册登录、队列管理、topic 管理和消息操作。
- 内网调用端：JSON API，信任前置网关注入的 `X-Tenant-ID` 或 `X-User-ID`，面向业务服务生产和消费消息。

## 功能

- 邀请码注册，邀请码从 `.env` 的 `invite_code` 读取。
- 用户级租户隔离，不同用户看不到彼此队列和 topic。
- 队列创建、列表、详情、描述更新、删除。
- 消息发送、批量发送、延迟发送、读取、长轮询读取。
- 消息确认删除、归档、可见性超时调整。
- 队列清空和指标查询。
- FIFO 分组消息，使用 `group_id` 写入 PGMQ `x-pgmq-group` header。
- 服务层 topic 路由，一个 topic 可绑定多个队列并 fan-out 投递。

## 环境要求

- Go 1.26 或更新版本。
- PostgreSQL。
- 已安装并启用 PGMQ 扩展。

服务启动时会自动迁移应用表，并检查 PGMQ schema 和核心函数是否可用。生产环境也可以参考 `migrations/001_init.sql` 手动审计或执行表结构初始化。

## 配置

复制示例配置：

```powershell
Copy-Item .env.example .env
```

编辑 `.env`：

```env
pg_host=127.0.0.1
pg_port=5432
pg_user=postgres
pg_password=postgres
pg_database=simple_mq
pg_sslmode=disable

invite_code=change-me-invite
session_secret=change-me-at-least-32-characters

public_addr=:8080
internal_addr=127.0.0.1:8081
cookie_secure=false
auto_migrate=true
```

## 运行

```powershell
go mod tidy
go run ./cmd/server
```

公网 UI 默认地址：

```text
http://localhost:8080
```

内网 API 默认地址：

```text
http://127.0.0.1:8081
```

## 测试

```powershell
go test ./...
```

当前测试不依赖真实 PostgreSQL/PGMQ，主要覆盖配置、租户命名、session、JSON 解析和内网身份边界。

## 文档

- 产品文档：[docs/product.md](docs/product.md)
- 开发文档：[docs/development.md](docs/development.md)
- 用户手册：[docs/user-manual.md](docs/user-manual.md)
- 优化后的需求 Prompt：[docs/optimized-prompt.md](docs/optimized-prompt.md)
