# Domus CNB 云端构建与部署

本流程在 CNB 构建 `linux/amd64` 镜像。分支 `main` 保留现有版本，`domus-oidc` 保存统一认证版本。两个平台相同分支应指向相同提交。

## 推送和构建

本地配置两个远端，GitHub 使用 `origin`，CNB 使用 `cnb`。

```bash
git remote -v
git push origin domus-oidc
git push cnb domus-oidc
```

CNB 仅支持 HTTPS，用户名填 `cnb`，密码填 CNB 访问令牌。浏览器登录状态不会自动成为终端 Git 凭据。不要把令牌写进远端 URL 或提交文件。

推送到 CNB 的 `domus-oidc` 会触发 `.cnb.yml`。也可以在该分支页面点击“构建 x86 镜像”。构建使用 8 核 amd64 节点，依次构建 ui、app、docreader，复用制品库缓存。app 保留内置 anydoc 解析引擎。首次构建需要下载 Go、Rust、Node、Python 和系统依赖。

在 CNB 的“云原生构建”确认三个组件均构建成功，再在“制品”复制完整镜像仓库地址。构建日志会输出三个不可变标签，格式如下。

```text
<镜像仓库>:ui-domus-oidc-<8位提交号>
<镜像仓库>:app-domus-oidc-<8位提交号>
<镜像仓库>:docreader-domus-oidc-<8位提交号>
```

同时发布不带提交号的 `ui-domus-oidc`、`app-domus-oidc` 和 `docreader-domus-oidc`，服务器推荐使用带提交号的标签。

## 首次部署

服务器准备 Docker Engine 和 Docker Compose v2。取得本次提交的代码或匹配部署文件，至少保留 `docker-compose.yml`、`deploy/compose.cnb.yml`、`deploy/prepare-config.sh` 和 `config/`。

```bash
cd /opt/domus
cp deploy/prepare-config.sh ./prepare-config.sh
printf 'DOMUS_IMAGE_PREFIX=unused\nDOMUS_VERSION=unused\n' > release.env
bash prepare-config.sh
chmod 600 .env
```

在私有 `.env` 中补充以下配置。`DOMUS_CNB_IMAGE_REPO` 使用 CNB 制品页面复制的真实完整地址，`DOMUS_CNB_VERSION` 使用成功构建的标签后缀。

```dotenv
DOMUS_CNB_IMAGE_REPO=<CNB镜像仓库完整地址>
DOMUS_CNB_VERSION=domus-oidc-<8位提交号>
OIDC_AUTH_ENABLE=true
OIDC_AUTH_PKCE_ENABLED=true
OIDC_AUTH_CLIENT_ID=<认证中心分配的ID>
OIDC_AUTH_CLIENT_SECRET=<服务器私有密钥>
OIDC_AUTH_ISSUER_URL=<认证中心Issuer>
OIDC_AUTH_DISCOVERY_URL=<认证中心Discovery地址>
DOMUS_FRONTEND_BASE_URL=https://kb.example.com
DOMUS_PORTAL_BASE_URL=<官网地址>
# 产品内统一退出必填：使用官网 HTTPS 源站地址，不要填写 Issuer 地址
SYSTEM_AES_KEY=<固定的 32 字节密钥>
```

不要把本地调试地址填入服务器配置。认证中心需要登记实际外部地址。

| 项目 | 示例 |
| --- | --- |
| APP_KEY | ekb |
| 登录页面 | `https://kb.example.com/login` |
| SSO 接口 | `https://kb.example.com/api/v1/auth/sso/login` |
| OIDC 回调 | `https://kb.example.com/api/v1/auth/sso/callback` |
| 后通道退出 | `https://kb.example.com/api/v1/auth/sso/backchannel-logout` |
| 模式和角色 | C 端，contributor |

定义命令后启动五个基础服务。

```bash
function domus_compose() {
  docker compose -p domus --env-file .env -f docker-compose.yml -f deploy/compose.cnb.yml "$@"
}
domus_compose config --quiet
domus_compose pull postgres redis docreader app frontend
domus_compose up -d --no-build postgres redis docreader app frontend
domus_compose ps
curl -f http://127.0.0.1:18080/health
```

默认前端在服务器 `8088` 端口。反向代理应把实际外部域名转发到该端口并保留协议和 Host。Docker 本身不会申请 HTTPS 证书。模型服务、知识库及可选图数据库需另行配置。

私有制品需要先按 CNB 制品页面提示执行 `docker login`，使用具备制品读取权限的令牌，并通过 `--password-stdin` 输入，避免明文命令历史。

## 现有实例升级

先备份数据库、文件卷和私有配置，保持原 Compose project name。历史部署为 `domus-acceptance` 时，将上面的 `-p domus` 改为 `-p domus-acceptance`，并核对现有容器的 Mounts。保留数据库名称、密码、JWT_SECRET、SYSTEM_AES_KEY 和文件卷映射。

源码含标识硬切换。若旧版使用旧数据库或数据标识，应先核对迁移方案，不能依靠新建空白卷完成升级。修改镜像配置不会迁移现有数据。

将匹配部署文件更新后，只修改 `.env` 的镜像标签并执行。

```bash
domus_compose pull app frontend docreader
domus_compose up -d --no-build app frontend docreader
domus_compose ps
domus_compose logs --tail=100 app
```

不要执行 `down -v`。回滚时恢复旧镜像标签，若数据库结构已经变化，还应使用升级前备份恢复匹配的数据。不能承诺仅换回旧镜像就兼容已迁移的数据库。

## 验收边界

依次检查健康接口、首次开户、重复登录、票据一次性兑换、本地退出、后通道退出和权限隔离。当前本地退出保留认证中心登录会话，再次统一登录可能静默进入，全站退出尚未实现。

amd64 镜像适配 CPU 架构，CentOS 7 旧内核和 Docker/seccomp 组合仍需在目标机验收。
