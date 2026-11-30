# 部署与运维手册

> 适用版本：v1.2（2026-11）
> 读者：实施工程师、运维、SRE
> 相关：[系统操作手册](./OPERATIONS_MANUAL.md) · [API 参考](./API_REFERENCE.md) · [MCP 接入](./MCP_GUIDE.md)

---

## 1. 架构与端口

```
浏览器 / 手机 / 外部 Agent
          │
          ▼
   frontend (Nginx :80)  ── 静态 SPA + /api 反向代理
          │  /api/
          ▼
   backend (Go :8080)  ── Gin + GORM + JWT
        │        │
        ▼        ▼
   postgres   redis
   :5432      :6379
```

| 服务 | 镜像 | 容器内端口 | 宿主机默认 | 说明 |
|---|---|---|---|---|
| postgres | `postgres:15-alpine` | 5432 | 不暴露（仅内网） | 唯一数据源 |
| redis | `redis:7-alpine` | 6379 | 不暴露（仅内网） | 缓存/会话辅助 |
| backend | 本地构建 `backend/Dockerfile` | 8080 | `127.0.0.1:9000` | API、Swagger、MCP |
| frontend | 本地构建 `frontend/Dockerfile` | 80 | `127.0.0.1:3000` | SPA + 代理 |

> 默认只绑 `127.0.0.1`，由宿主机 Nginx 统一对外；直接对公网暴露时把 `EMS_BIND_HOST` 改成 `0.0.0.0`，并自行加 HTTPS。

**单一存储模式**：自 T03 起只有 PostgreSQL 一条路径，`EMS_STORAGE_MODE=memory` 已删除。设了非 `database` 值只会在启动日志里警告并被忽略。

---

## 2. 前置条件

| 项 | 最低 | 推荐 |
|---|---|---|
| Docker | 24+ | 最新稳定版 |
| Docker Compose | v2 插件 | 最新 |
| 内存 | 4 GB | 8 GB（含构建） |
| 磁盘 | 20 GB | 50 GB（上传手册与备份） |
| 域名 | 可选 | 生产必须，用于飞书回调与二维码 |

端口：宿主机需要 `3000`（前端）与 `9000`（后端，可选，仅供调试）。数据库与 Redis 不需要对外。

---

## 3. 首次部署（Docker Compose）

```bash
git clone https://github.com/Feng-H/EAM-Agent.git
cd EAM-Agent

cp .env.example .env
# 必改：数据库密码、JWT 密钥
sed -i "s/^EMS_DATABASE_PASSWORD=.*/EMS_DATABASE_PASSWORD=$(openssl rand -hex 16)/" .env
echo "EMS_JWT_SECRET=$(openssl rand -hex 32)" >> .env
# 按需：LLM、域名
vi .env

docker compose up -d --build
docker compose ps
```

首次启动后端会：

1. 连接 PostgreSQL；
2. `AutoMigrate` 建全部表（30+ 实体）；
3. 执行种子数据：组织、账号、设备类型、备件、100 台设备、15 天以上历史；
4. 开始监听。

验证：

```bash
curl -i http://127.0.0.1:3000/health          # 200 healthy
curl -i http://127.0.0.1:3000/api/v1/auth/login -X POST \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}'   # 200 + token
```

浏览器打开 `http://<服务器IP>:3000`，用 `admin / admin123` 登录，**立刻改密**。

> 种子数据只在业务表为空（设备 < 100 台）时写入；重复启动不会重复生成。

---

## 4. 环境变量

全部变量以 `EMS_` 为前缀，`.env` 由 compose 注入。完整模板见 [.env.example](../.env.example)。

### 4.1 部署与端口

| 变量 | 默认 | 说明 |
|---|---|---|
| `EMS_BIND_HOST` | `127.0.0.1` | 端口绑定地址 |
| `EMS_FRONTEND_PORT` | `3000` | 前端宿主机端口 |
| `EMS_BACKEND_PORT` | `9000` | 后端宿主机端口 |
| `EMS_POSTGRES_PORT` | `5432` | 仅本地调试时取消 compose 注释 |
| `EMS_REDIS_PORT` | `6379` | 同上 |

### 4.2 数据库与认证

| 变量 | 默认 | 说明 |
|---|---|---|
| `EMS_DATABASE_HOST` | compose 里 `postgres` | 数据库主机 |
| `EMS_DATABASE_PORT` | `5432` | |
| `EMS_DATABASE_USER` | `ems` | |
| `EMS_DATABASE_PASSWORD` | `changeme` | **必须改** |
| `EMS_DATABASE_NAME` | `ems_db` | |
| `EMS_REDIS_HOST` | compose 里 `redis` | |
| `EMS_REDIS_PASSWORD` | 空 | |
| `EMS_JWT_SECRET` | 空 | **必须设置**，否则 Token 不可信 |

### 4.3 应用与 LLM

| 变量 | 默认 | 说明 |
|---|---|---|
| `EMS_SERVER_MODE` | compose 里 `release` | `debug` / `release` |
| `EMS_DOMAIN` | `ems.example.com` | 对外域名 |
| `EMS_APP_BASE_URL` | `https://${EMS_DOMAIN}` | 应用地址 |
| `EMS_APP_QR_CODE_BASE_URL` | `https://${EMS_DOMAIN}/equipment/` | 二维码跳转前缀 |
| `EMS_LLM_PROVIDER` | `openai` | OpenAI 兼容 |
| `EMS_LLM_BASE_URL` | SiliconFlow | |
| `EMS_LLM_API_KEY` | 空 | 空则 AI 进入规则模式 |
| `EMS_LLM_MODEL` | `deepseek-ai/DeepSeek-V3` | |
| `EMS_LARK_APP_ID` / `EMS_LARK_APP_SECRET` | 空 | 也可在页面按用户配置 |

> 修改 `.env` 后需要 `docker compose up -d` 让容器重建环境变量；`restart` 不一定生效。

---

## 5. 反向代理与 HTTPS

宿主机 Nginx（或 1Panel/NPM）反代到 `127.0.0.1:3000` 即可，前端容器里的 Nginx 已经处理：

- SPA history 路由回退；
- `/api/` 代理到后端（含 30s 超时）；
- 登录接口单独限流（5 次/分，burst 3）；
- 通用接口 10 r/s；
- 静态资源 1 年缓存，`index.html` 不缓存；
- 请求体上限 **50 MB**（影响 PDF 手册上传）；外层反向代理若限制更小需同步调大。

示例：

```nginx
server {
    listen 443 ssl http2;
    server_name ems.example.com;

    ssl_certificate     /etc/letsencrypt/live/ems.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/ems.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 120s;
    }

    client_max_body_size 20m;   # 需要上传更大手册时调大
}
```

换域名后必须同步：`EMS_DOMAIN`、`EMS_APP_BASE_URL`、`EMS_APP_QR_CODE_BASE_URL`，否则已打印的二维码与新生成的二维码会指向旧地址。

---

## 6. 本地开发

### 6.1 依赖

- Go **1.24+**（`backend/go.mod` 声明 `go 1.24.1`）
- Node **20+**（建议 22，前端用 Vite 7）
- PostgreSQL 15、Redis 7（可用 Docker 起）

### 6.2 方式一：脚本

```bash
./start-dev.sh     # 起 PG/Redis 容器，再本地跑 go run + npm run dev
./stop-dev.sh      # 停掉
```

- 前端：`http://localhost:5173`
- 后端：`http://localhost:8080`
- 日志：`/tmp/ems-backend.log`、`/tmp/ems-frontend.log`

### 6.3 方式二：手动

```bash
docker compose up -d postgres redis
cd backend && go run main.go
cd frontend && npm install && npm run dev
```

### 6.4 测试

后端测试 **跑真库，不 mock、不跳过**：

```bash
docker run -d --name ems-test-pg -p 5432:5432 \
  -e POSTGRES_USER=ems -e POSTGRES_PASSWORD=ems123 \
  -e POSTGRES_DB=ems_test postgres:15-alpine

cd backend
EMS_TEST_DATABASE_DSN='host=127.0.0.1 port=5432 user=ems password=ems123 dbname=ems_test sslmode=disable' \
  go test ./...
```

每个测试进程用独立 schema，可以并行。前端检查：

```bash
cd frontend
npm run build
npx vue-tsc --noEmit      # 仓库没有 type-check 脚本，vue-tsc 等价
```

---

## 7. 数据备份与恢复

### 7.1 备份

```bash
# 逻辑备份（推荐，每天一次）
docker compose exec -T postgres pg_dump -U ems -d ems_db -Fc > backup_$(date +%F).dump

# 上传的技术手册与日志在卷里
docker run --rm -v eam-agent_backend_uploads:/data -v $(pwd):/backup alpine \
  tar czf /backup/uploads_$(date +%F).tar.gz -C /data .
```

> 卷名随 compose 项目名变化，用 `docker volume ls` 确认。

### 7.2 恢复

```bash
docker compose stop backend
docker compose exec -T postgres pg_restore -U ems -d ems_db --clean --if-exists < backup_2026-11-30.dump
docker compose start backend
```

恢复后确认 `/health` 与登录正常。

### 7.3 重置（会清空数据）

```bash
docker compose down -v
docker compose up -d --build     # 重新建表并灌种子数据
```

---

## 8. 升级

```bash
git fetch origin
git log --oneline HEAD..origin/main     # 先看变更
git pull --ff-only

docker compose up -d --build            # 重建后端与前端
docker compose ps                       # 等 healthy
curl -f http://127.0.0.1:3000/health
```

注意事项：

- 表结构由 GORM `AutoMigrate` 自动增量迁移，一般无需手工 SQL；破坏性变更以发布说明为准。
- 升级前先备份（第 7 章）。
- 后端启动是"先迁移再服务"，重建期间有短暂 502 属正常。

---

## 9. 监控与排障

### 9.1 健康检查

| 检查 | 地址 |
|---|---|
| 前端 | `GET http://<host>:3000/health` → `healthy` |
| 后端 | `GET http://127.0.0.1:9000/health` → JSON |
| 容器 | `docker compose ps` 的 healthy 状态 |

### 9.2 日志

```bash
docker compose logs -f backend
docker compose logs -f frontend
docker compose logs --tail=200 postgres
```

后端日志会打印：配置加载、数据库连接、迁移、种子、以及每条请求的 trace id（排障时带上它）。

### 9.3 常见故障

| 现象 | 排查 |
|---|---|
| 前端 502 | 后端未 healthy：`docker compose logs backend`；多为数据库没起来或密码不符 |
| 登录 401 且密码正确 | 账号未审批或被停用；或数据库被重置过 |
| 启动即退出 "JWT secret" | `.env` 未设 `EMS_JWT_SECRET` |
| 上传 PDF 413 | 前端容器上限 50M；检查外层反向代理的 `client_max_body_size` 是否需要调大 |
| 二维码打开 404 | 二维码基地址与当前域名不一致，改 `EMS_APP_QR_CODE_BASE_URL` |
| 飞书校验失败 | 先在系统保存配置，再填飞书回调地址；确认公网可达 |
| AI 无回复/很空 | 未配置 `EMS_LLM_API_KEY`，或模型名/网关错误 |
| 统计数字为空 | 种子只在空库执行；检查设备是否 ≥100 导致跳过 |
| 磁盘涨满 | 检查 postgres 卷与 backend 日志卷；配置日志轮转与备份清理 |

### 9.4 进入数据库

```bash
docker compose exec postgres psql -U ems -d ems_db
# 常用
\dt
select count(*) from equipments;
select username, role, approval_status from users;
```

---

## 10. 安全基线

1. 修改 `admin` 默认密码；演示账号对外前删除或改密。
2. `EMS_JWT_SECRET` 用 32 字节以上随机值，且不要提交进仓库。
3. 数据库/Redis 不对公网暴露；只开 443。
4. 反向代理开启 HTTPS；飞书回调必须 HTTPS。
5. API Key 只用最小 Scope，设置有效期；离职人员及时停用。
6. 定期备份并演练恢复。
7. 生产环境把 `EMS_SERVER_MODE` 设为 `release`。

---

## 11. 演示环境（内部）

演示站不随仓库发布，需要时从 **已合并的 main** 构建。内部使用 Insta box 沙箱（与 CI 同一套环境）。先发布端口拿到公开 URL，再按它配置域名与二维码前缀：

```bash
instabox create --name eam-demo
instabox push eam-demo /path/to/EAM-Agent eam-app
URL=$(instabox port publish eam-demo 3000 --name demo | grep -o 'https://[^ ]*' | head -1)

instabox exec --background eam-demo -- "cd /data/home/eam-app \
  && cp .env.example .env \
  && sed -i 's/^EMS_BIND_HOST=.*/EMS_BIND_HOST=0.0.0.0/' .env \
  && sed -i 's/^EMS_DATABASE_PASSWORD=.*/EMS_DATABASE_PASSWORD=<pass>/' .env \
  && echo EMS_JWT_SECRET=<secret> >> .env \
  && sed -i 's|^EMS_DOMAIN=.*|EMS_DOMAIN=${URL#https://}|' .env \
  && sed -i 's|^EMS_APP_BASE_URL=.*|EMS_APP_BASE_URL=$URL|' .env \
  && sed -i 's|^EMS_APP_QR_CODE_BASE_URL=.*|EMS_APP_QR_CODE_BASE_URL=$URL/equipment/|' .env \
  && docker compose up -d --build"
```

`EMS_BIND_HOST=0.0.0.0` 是必需的：端口发布从沙箱外部访问 3000，绑到 `127.0.0.1` 会连不上。

**公开账号要清掉首登改密标志**：`User.MustChangePassword` 默认为 `true`，访客一登录就会被迫改掉共享密码。种子完成后执行：

```bash
instabox exec eam-demo -- 'cd /data/home/eam-app && docker compose exec -T postgres psql -U ems -d ems_db -c "UPDATE users SET must_change_password=false, first_login=false WHERE username IN ('"'"'demo_supervisor'"'"','"'"'admin'"'"','"'"'operator_1'"'"','"'"'maint_1'"'"','"'"'eng_1'"'"');"'
```

验证：

```bash
curl -fsS $URL/health
curl -fsS -X POST $URL/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"username":"demo_supervisor","password":"admin123"}' | jq '.user_info'
```

公开访问用 `demo_supervisor / admin123`（只读演示工厂），不要把全局 `admin` 发出去。沙箱是临时环境，密码泄露后重建即可。

> 免费沙箱闲置 30 分钟自动挂起，需要 `instabox wake eam-demo`。

---

## 12. 发布检查清单

- [ ] 已备份数据库
- [ ] `.env` 中密码/密钥均为随机值，未提交
- [ ] `docker compose up -d --build` 后四个容器 healthy
- [ ] `/health` 前后端均 200
- [ ] 用管理员登录、改密成功
- [ ] 点检 → 自动报修 → 派单 → 维修 → 确认 → 审核闭环跑通
- [ ] 驾驶舱有数据
- [ ] 二维码指向正确域名
- [ ] 飞书回调校验通过（如启用）
- [ ] API Key 能发现并调用工具（如启用 Agent）
