# Domus 企业知识库与问数平台

面向企业文档管理、知识检索与智能问答的客户部署版本。当前仓库为 Domus 定制源码，浏览器标题、登录及侧栏品牌、构建产物和发布镜像采用 Domus 命名。

## 开发与部署流程

```text
本地修改和测试 → 提交并推送 GitHub → Actions 构建并发布 GHCR 镜像 → 服务器拉取并启动
```

源码仓库：[EsenWang/rag-knowledge-base](https://github.com/EsenWang/rag-knowledge-base)。日常开发使用源码运行；准备上线时才构建生产镜像。推送代码、发布镜像和更新服务器是三个独立步骤。

## 源码与本地开发

```bash
git clone git@github.com:EsenWang/rag-knowledge-base.git
cd rag-knowledge-base
```

当前开发方式是前端 Vite、后端 Go/Air，基础设施使用 Docker。首次环境配置及启动说明见 [本地开发指南](website-docs/06-development/01-dev-guide.md)。不需要每次修改都重建 Docker 镜像。

修改后运行对应模块的测试或构建，确认通过再提交。只暂存需要交付的源码和文档；`.env`、密钥、数据库、上传文件及本地私有记录不要提交。

## 使用 Actions 发布镜像

1. 将本地修改提交并推送到 `main`。
2. 打开 [Publish Domus to GHCR](https://github.com/EsenWang/rag-knowledge-base/actions/workflows/docker-image.yml)，点击 **Run workflow**，选择 `main`。
3. 在 `version` 填写一个未使用的新标签，例如 `domus-20261210-02`。每次发布更换标签，不覆盖旧版本，不使用 `latest` 或 `main`。
4. 运行后核对详情页的源码提交，等待三个 `build` 任务及 `deployment-files` 全部成功。
5. 在详情页底部 **Artifacts** 下载 **domus-deployment**。解压 ZIP 后得到 `domus-deploy.tar.gz` 和 `domus-deploy.tar.gz.sha256`，将这两个文件上传到服务器。

发布任务固定构建 `linux/amd64`，对应 Linux x86_64。Windows 或 macOS 开发电脑的架构不会改变该工作流的目标架构；其他系统（包括 CentOS 7）的宿主内核和 Docker 兼容性仍需在目标机验收。

| 组件 | 镜像地址（将 `<version>` 换成实际发布标签） |
| --- | --- |
| 前端 | `ghcr.io/esenwang/domus-ui:<version>` |
| 后端 | `ghcr.io/esenwang/domus-app:<version>` |
| 文档解析 | `ghcr.io/esenwang/domus-docreader:<version>` |

**镜像存放在 GHCR，Artifacts 中的部署包只包含配置、脚本和手册，不包含 Docker 镜像。** `.dockerbuild` 文件是构建记录，不是部署包。可选的 `domus-sandbox` 不在上述三个核心镜像的发布任务中。

Actions 使用 GitHub 自动提供的临时 `GITHUB_TOKEN` 发布，不需要手动填写 Docker Hub 密码。已有 GHCR 包迁移到新仓库时，需要在各包的 **Package settings → Manage Actions access** 中给予该仓库 **Write** 权限。

2026-12-10 已完成一次[发布验证](https://github.com/EsenWang/rag-knowledge-base/actions/runs/48455920805)：标签 `domus-20261210-01`，对应源码提交 `af31f335e86ad1d225ec5f7442694a301e7a60df`，三个镜像与部署包任务均成功。此记录不代表服务器已经升级，也不代表后续提交已包含在该标签中。

## 服务器首次部署

以下命令用于**新的空白实例**，示例目录为 `/opt/domus`，Compose 项目名固定为 `domus`。已有账号和知识库的实例请先看下一节，不要重新初始化。

服务器需安装 Docker Engine、Docker Compose v2，并具备 `bash`、`openssl`、`tar`、`sha256sum` 和 `curl`。以有 Docker 操作权限的账号执行，先检查：

```bash
uname -m
docker --version
docker compose version
mkdir -p /opt/domus
```

目标架构应为 `x86_64`。将同一次成功发布的两个部署文件上传到 `/opt/domus` 后，在服务器执行：

```bash
cd /opt/domus
sha256sum -c domus-deploy.tar.gz.sha256
```

只有校验通过才继续；下列步骤中任一命令失败都先停止并排查。

```bash
tar -xzf domus-deploy.tar.gz
cat SOURCE_COMMIT
cat release.env
bash prepare-config.sh
```

`SOURCE_COMMIT` 和 `release.env` 应与所选 Actions 发布记录一致。`prepare-config.sh` 仅用于首次安装，生成权限为 `600` 的 `.env`，自动创建数据库口令、Redis 口令及应用密钥；已有 `.env` 时会拒绝覆盖。请妥善保存该文件，升级时继续使用。

每次重新登录服务器后，先进入部署目录并定义 `dc`：

```bash
cd /opt/domus
unset DOMUS_VERSION
export DOMUS_IMAGE_PREFIX=ghcr.io/esenwang

dc() {
  docker compose -p domus \
    --env-file .env --env-file release.env \
    -f docker-compose.yml -f compose.server.yml "$@"
}

dc config --quiet
dc config --images frontend app docreader
dc pull frontend app docreader postgres redis
```

三个应用镜像必须使用同一发布标签。拉取完成后，核对架构及源码提交：

```bash
release_tag=$(sed -n 's/^DOMUS_VERSION=//p' release.env)
for image in domus-ui domus-app domus-docreader; do
  docker image inspect "${DOMUS_IMAGE_PREFIX}/${image}:${release_tag}" \
    --format '{{.Os}}/{{.Architecture}} {{index .Config.Labels "org.opencontainers.image.revision"}}'
done
cat SOURCE_COMMIT
```

三个结果应均为 `linux/amd64`，且 revision 与 `SOURCE_COMMIT` 一致。确认后启动：

```bash
dc up -d --no-build frontend app docreader postgres redis
dc ps
curl -f http://127.0.0.1:18080/health
curl -I http://127.0.0.1:8088/
dc logs --tail=100 app docreader frontend
```

默认浏览器入口为 `http://服务器IP:8088/`，需允许访问前端端口；后端默认仅绑定服务器回环地址 `127.0.0.1:18080`。如修改 `.env` 的端口，检查命令和访问地址也要对应修改。

首次进入后完成账号注册/登录、模型配置，并验收文件上传、解析、知识检索、问答和引用跳转。新实例不会自动包含本地开发环境的账号、模型配置和知识库；HTTP 健康检查通过也不等于这些业务流程已验收。

如果 GHCR 拉取慢或失败，Docker Hub 的镜像源配置不一定对 GHCR 生效。可选择可信且支持 GHCR 的代理，通过 `DOMUS_IMAGE_PREFIX` 切换前缀，再重新执行 `dc config --images` 和 `dc pull`；保留原 `release.env`，不要把私有仓库令牌交给公共代理。代理可用性和速度以目标服务器实测为准。

## 已有实例升级与回滚

更新顺序：**发布新标签 → 下载对应部署包 → 备份 → 拉取镜像 → 切换 → 业务验收**。完整备份、更新及回滚命令见 [版本迭代操作手册](docs/version-iteration.md)。手册中的目录、端口和日期标签是示例，应替换为当前实例的实际值。

- 先用 `docker compose ls` 确认原部署目录、Compose 项目名及覆盖文件。升级沿用原项目名和数据卷，不能把上面的首次安装示例直接套到现有实例。
- 新包先解压到单独目录，核对 `SOURCE_COMMIT`、标签及配置差异。暂停业务写入后备份 `.env`、部署配置、数据库、上传文件和实际启用的其他存储。
- 保留现有 `.env`、数据库口令、JWT Secret 和加密密钥，不再次运行 `prepare-config.sh`，不执行会删除数据卷的 `docker compose down -v`。
- 普通常规更新只拉取 `frontend app docreader`，核验后使用手册中的 `--no-deps` 步骤切换；不要顺便升级数据库或更换数据卷。
- 验收原账号登录、历史文件读取、上传解析、问答及引用。需要回滚时恢复匹配版本的配置和镜像；若 schema 或数据格式已改变，还需要恢复匹配的数据备份。

从旧标签 `1` 或旧命名版本升级，涉及配置和持久化标识变化，需先按 [命名硬切换说明](docs/domus-hard-cutover.md) 准备迁移；常规换镜像不会自动迁移已有知识库数据。

## 文档导航

| 需要做什么 | 文档 |
| --- | --- |
| 查看产品、使用、API 和开发文档 | [文档总入口](website-docs/README.md) |
| 本地源码开发与调试 | [开发指南](website-docs/06-development/01-dev-guide.md) |
| Actions 发布、服务器更新、备份与回滚 | [版本迭代操作手册](docs/version-iteration.md) |
| 安装方式与部署配置 | [安装部署指南](website-docs/01-getting-started/02-installation.md) |
| 了解镜像、程序与部署命名 | [Domus 部署命名与发布说明](docs/domus-deployment.md) |
| 迁移旧配置、存储与资源标识 | [命名硬切换说明](docs/domus-hard-cutover.md) |
| 通过域名子路径提供服务 | [子路径部署说明](docs/subpath-deployment.md) |
| 排查启动、解析与升级问题 | [常见问题与升级排障](website-docs/01-getting-started/05-troubleshooting.md) |
| 对接外部应用 | [API 参考](website-docs/04-api/01-api-overview.md) |

## 当前定制范围

客户可见平台名称为 **Domus 企业知识库与问数平台**。当前版本已移除共享空间管理、自动化、工具箱独立页面及部分上游集成入口；保留知识库、聊天、智能体及其共用运行能力。上游历史文档中的功能列表不等同于本定制版的交付范围。

## 命名与许可

原作者与第三方的许可、版权及来源说明保留于 [LICENSE](LICENSE) 和 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。本分支的代码模块、配置、客户端、资源协议与部署默认名称统一使用 Domus，不提供旧名称兼容入口。已有部署升级前请先备份并按 [命名迁移说明](docs/domus-hard-cutover.md) 迁移。
