# Domus 本机开发说明

工作目录为当前仓库根目录，可运行 `git rev-parse --show-toplevel` 确认。

2026-11-20 验证：原生 Go 后端（anydoc 已链接）构建通过；配置模块测试通过；前端导航/路由测试 9 项通过；后端健康接口及经 Vite 代理的认证配置接口均返回 HTTP 200；浏览器显示登录页。登录后的菜单、模型问答和生产镜像构建尚未在本轮验证。

## 日常开发

- 前端：<http://127.0.0.1:5173/>，Vite 提供源码和热更新。
- 后端：<http://127.0.0.1:8080/health>，本机 Go + Air，修改 Go 文件后自动编译、重启。
- PostgreSQL、Redis、Docreader 继续使用当前项目 Docker 服务和原数据卷。
- 生产 App、前端容器保持停止。不要同时启动生产 App 和开发后端。

先在项目根目录启动基础服务：

```bash
docker compose -p domus-current -f docker-compose.yml -f docker-compose.local.yml up -d --no-build postgres redis docreader
```

终端一，在项目根目录启动后端：

```bash
bash .local-tools/start-backend.sh
```

终端二，在项目根目录启动前端：

```bash
cd frontend
VITE_DEV_PROXY_TARGET=http://127.0.0.1:8080 npm run dev -- --host 127.0.0.1 --port 5173 --strictPort
```

停止自己终端中的开发服务使用 Ctrl+C。端口已占用时先确认现有进程，不重复启动。

开发基础服务只绑定回环地址：PostgreSQL 15432、Redis 16379、Docreader 15051。开发配置关闭自动数据库迁移；涉及 schema 的改动另行确认。

`.local-tools` 中的 Go 1.26.0、Air 1.67.4 和启动配置是本机准备的工具，不纳入 Git。`.env`、`.env.local`、`docker-compose.local.yml` 包含本机配置，不提交。当前 anydoc 静态库为 macOS ARM64，不能用于 Linux 镜像。

## 验收与上线

修改完成后先运行相关测试和前端构建，再构建生产镜像。生产镜像与开发模式分别验收；开发服务能运行不代表生产镜像已验证。

CentOS 7 x86 目标必须构建 `linux/amd64` 镜像；当前 Mac 的 ARM64 制品不能直接交付。生产数据库迁移、备份和镜像替换单独执行，不把本机开发数据自动同步到服务器。

## 回到保留的生产镜像

先停止本机 Air 和 Vite，再在项目根目录执行：

```bash
docker compose -p domus-current -f docker-compose.yml -f docker-compose.local.yml up -d --no-build app frontend
```

随后检查后端健康接口和 <http://127.0.0.1/>。构建缓存清理不会更新保留的镜像，因此该入口可能仍显示此前版本的 UI。
