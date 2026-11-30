# Domus 版本迭代操作手册

适用：当前独立仓库的 Linux x86_64 Docker 部署。服务器使用 Ubuntu，服务器端不编译源码。本手册不要求更换 Docker 镜像源，也不要求每次更新重建数据库。

## 1. 先分清四步

```text
本地改代码、测试 → Git 提交并推送 → Actions 发布新标签 → 服务器拉取并切换
```

这四步相互独立。推送代码不等于镜像发布完成；镜像发布不等于服务器已更新。Actions 构建选中分支上的 Git 提交，不会读取电脑上尚未提交的代码。

- 仓库：<https://github.com/EsenWang/rag-knowledge-base>
- 发布入口：[Publish Domus to GHCR](https://github.com/EsenWang/rag-knowledge-base/actions/workflows/docker-image.yml)
- 核心镜像：`domus-ui`、`domus-app`、`domus-docreader`。
- 本次新版本建议标签：`domus-20261127-02`。这是待运行时填写的标签，不表示已经发布；以后每次换成一个未使用的新标签。
- 不覆盖历史标签 `1`，不使用 `latest` 或 `main` 作为交付标签。
- Docker 目标为 `linux/amd64`；沙箱镜像不属于当前三个核心镜像发布任务。

## 2. 本次从旧标签 1 切换的特殊步骤

2026-11-27 首次发布的标签 `1` 来自提交 `4144ca79845efc60f277488fa5973006e5e1207e`。该版本还没有本地完整的 Domus 命名迁移和功能裁剪。本次推送后的版本采用新环境变量、客户端与资源引用命名，是一次硬切换。

因此第一次部署完整定制版，推荐使用**新目录、新项目名和新数据卷**验收。原目录保留；原有 0.7.0 或标签 `1` 的数据库、模型 provider 设置、会话引用等不在本操作中自动迁移。已有业务数据要保留时，先按 [命名硬切换说明](domus-hard-cutover.md) 准备专门迁移，不直接复用数据库试启动。

下面首次部署用 `/www/rkb-domus`，项目名固定 `domus`，前端端口 `8089`，后端回环端口 `18081`，与原试装的 8088/18080 区分。日后更新始终沿用这套目录、项目名和密钥。

## 3. 日常在电脑上改代码、测试和推送

本次本地源码目录是 `/Users/wangyixin/Documents/ChatGPT/weknora/rag-knowledge-base`；其他电脑使用自己的 clone 目录。

```bash
cd /path/to/rag-knowledge-base
git switch main
git fetch origin
git status --short
git log --oneline HEAD..origin/main
```

确认没有未提交修改时，可执行 `git pull --ff-only`。有本地修改或分叉时先检查、提交并正常合并，禁止强推覆盖网页上的工作流修改。

改完运行对应检查；本项目自带的本机 Go 工具在 `.local-tools/go/bin`，该目录不纳入 Git。下面以 Go 已在 PATH 为例：

```bash
cd frontend
npm run build
cd ..
go test ./internal/router/... ./internal/config/... ./internal/modelcontext/...
```

修改 CLI 时进入 `cli` 执行 `go test -count=1 ./...` 和 `go vet ./...`。数据库、解析或检索等修改要增加对应测试；编译成功不代替真实问答验收。

按本次目的暂存实际文件，不执行 `git add .`：

```bash
git add path/to/changed-file
git diff --cached --stat
git diff --cached
git commit -m "fix(retrieval): improve document references"
git push origin main
git rev-parse HEAD
git ls-remote origin refs/heads/main
```

示例路径和提交信息需换成本次真实改动；确认两个 SHA 对应。`.env`、数据库、上传文件、本机运行工具、密钥及本地私有审计记录不提交。

## 4. 在 GitHub 手动重新打镜像

1. 打开仓库 Actions，选择 **Publish Domus to GHCR**。
2. 点击 **Run workflow**，选择 `main`。
3. version 填写 `domus-20261127-02`，后续发布改用未使用的新标签。
4. 点击运行，打开该次详情，核对源码提交是刚推送的版本。
5. 等 UI、App、Docreader 三项构建和 `deployment-files` 全部绿色。
6. 在详情页底部 Artifacts 下载 **domus-deployment**，不下载 `.dockerbuild` 记录。

本流程只手动发布，不需要新建 workflow 或另建仓库。发布使用仓库自动提供的 `GITHUB_TOKEN`；服务器不使用这个临时 Token。

三个镜像统一采用同一新标签，例如：

```text
ghcr.io/esenwang/domus-ui:domus-20261127-02
ghcr.io/esenwang/domus-app:domus-20261127-02
ghcr.io/esenwang/domus-docreader:domus-20261127-02
```

这段是标签命名示例，须等本次 Actions 全部成功后才能拉取。部分任务失败时不要部署这套混合产物；修复后使用新标签。

## 5. 首次部署完整 Domus 版

### 5.1 上传匹配的部署文件

将 Artifact 的 ZIP 在电脑解压，得到 `domus-deploy.tar.gz` 和 `domus-deploy.tar.gz.sha256`。

在服务器创建新目录：

```bash
mkdir -p /www/rkb-domus
```

电脑上传两个文件，替换实际 SSH 用户和地址，不在服务器执行 scp 的本地文件路径示例：

```bash
scp domus-deploy.tar.gz domus-deploy.tar.gz.sha256 SERVER_USER@SERVER_IP:/www/rkb-domus/
```

服务器执行：

```bash
cd /www/rkb-domus
sha256sum -c domus-deploy.tar.gz.sha256
tar -xzf domus-deploy.tar.gz
cat SOURCE_COMMIT
cat release.env
```

校验失败则停止，不执行解压或启动。`SOURCE_COMMIT` 必须对应本次推送，`release.env` 的版本必须对应此次成功标签。

新部署包已包含 `compose.server.yml`、`prepare-config.sh`、配置目录及本手册，使用它自带的文件，不再上传旧的 `compose.ghcr.yml`。

### 5.2 生成新安装的配置

```bash
FRONTEND_PORT=8089 APP_PORT=127.0.0.1:18081 bash prepare-config.sh
```

脚本仅创建不存在的 `.env`，自动生成独立数据库口令、Redis 口令、JWT Secret 和加密密钥，不打印密钥、不改服务器 Docker 配置、不启动服务。`.env` 已存在会拒绝覆盖。以后更新不再运行它。

本机模型、账号、知识库不会自动复制到服务器；首次安装使用空数据。

### 5.3 定义固定的部署命令

每次重新登录服务器，先执行这段：

```bash
cd /www/rkb-domus
unset DOMUS_VERSION
export DOMUS_IMAGE_PREFIX=ghcr.nju.edu.cn/esenwang

dc() {
  docker compose -p domus \
    --env-file .env --env-file release.env \
    -f docker-compose.yml -f compose.server.yml "$@"
}

dc config --quiet
dc config --images frontend app docreader
```

南京大学代理的用法是将 `ghcr.io` 换为 `ghcr.nju.edu.cn`，参见 [镜像站说明](https://doc.nju.edu.cn/books/e1654/page/ghcr)。2026-11-27 已校验旧标签 `1` 的三个镜像清单与源站一致；新标签的可用性和服务器速度需要每次实际拉取核对。私有包不向公共代理发送账号令牌，使用源站或自有仓库。

shell 中的 `DOMUS_IMAGE_PREFIX` 优先于环境文件，因此可选代理而不修改发行包的源站记录。`unset DOMUS_VERSION` 防止旧 shell 变量盖过新版本文件。

需要直连 GHCR 时执行：

```bash
export DOMUS_IMAGE_PREFIX=ghcr.io/esenwang
```

### 5.4 拉取、核对、启动

```bash
dc pull frontend app docreader postgres redis
```

在服务器核对三镜像内的源码标签。下例新版本值换成 `release.env` 的真实版本，三个 revision 都必须等于 `SOURCE_COMMIT`：

```bash
release_tag=$(sed -n 's/^DOMUS_VERSION=//p' release.env)
for image in domus-ui domus-app domus-docreader; do
  docker image inspect "${DOMUS_IMAGE_PREFIX}/${image}:${release_tag}" \
    --format '{{.Os}}/{{.Architecture}} {{index .Config.Labels "org.opencontainers.image.revision"}}'
done
cat SOURCE_COMMIT
```

确认一致后：

```bash
dc up -d --no-build frontend app docreader postgres redis
dc ps
curl -f http://127.0.0.1:18081/health
curl -I http://127.0.0.1:8089/
```

浏览器访问 `http://服务器IP:8089/`，由管理员开放此端口。注册/登录后配置服务器可访问的模型，完成样例上传、解析、检索问答和引用跳转。登录缓存已改名，浏览器需要重新登录。暂不开启沙箱、图谱及其他可选 profiles。

使用前端端口 8089 做独立验收，不会替换原试装入口。正式切换域名或端口属于验收后的运维步骤。

## 6. 后续常规更新：先备份，再切换

此节只适用于已经按上一节建立的 Domus 部署。项目名继续 `domus`，路径继续 `/www/rkb-domus`，不要在升级时随意改名；否则会连接到新的空数据卷。

### 6.1 保存新包并记录旧版本

在服务器的 `/www/rkb-domus` 创建 `incoming`，将**新一次** Actions 的两个部署文件上传到 `incoming/`。不要直接解压覆盖运行配置。示例命令按段执行；任何校验、备份、拉取失败都先停止，不继续下一段。

```bash
mkdir -p /www/rkb-domus/incoming
cd /www/rkb-domus/incoming
sha256sum -c domus-deploy.tar.gz.sha256
mkdir candidate
tar -xzf domus-deploy.tar.gz -C candidate
cat candidate/SOURCE_COMMIT
cat candidate/release.env
```

`candidate` 应为新建空目录，如存在先检查其中是否为上次包，另选空目录解压。核对 SHA、标签和变更说明。比较新旧配置：

```bash
cd /www/rkb-domus
diff -u docker-compose.yml incoming/candidate/docker-compose.yml
diff -ru config incoming/candidate/config
diff -u compose.server.yml incoming/candidate/compose.server.yml
```

`diff` 发现差异时返回 1 是正常比较结果。若涉及数据库镜像、数据卷、存储方式或 schema 升级，不能当作普通前端更新；先核对迁移及回滚要求。

### 6.2 备份配置与数据

先执行 5.3 定义 `dc`。进入维护窗口，暂停用户操作和外部写入，然后执行：

```bash
cd /www/rkb-domus
umask 077
backup_dir="/www/rkb-domus-backups/$(date +%Y%m%d-%H%M%S)"
mkdir -p "$backup_dir"
cp -p .env release.env SOURCE_COMMIT docker-compose.yml compose.server.yml "$backup_dir/"
cp -a config "$backup_dir/"
dc config --images > "$backup_dir/images.txt"

dc stop frontend app docreader
dc stop redis

dc exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > "$backup_dir/database.dump"
dc exec -T postgres pg_restore --list < "$backup_dir/database.dump" > "$backup_dir/database.list"
docker cp "$(dc ps -a -q app):/data/files" "$backup_dir/uploaded-files"
docker cp "$(dc ps -a -q redis):/data" "$backup_dir/redis-data"
echo "$backup_dir"
```

任一步失败就停止升级并检查，不带着失败的备份继续。`pg_restore --list` 验证备份可解析，不等同于完成恢复演练。文件可能很大，事先核实空间并将备份保存在受控位置。此备份覆盖核心本地文件存储，不覆盖另行接入的 S3、向量库或可选服务。

### 6.3 安装新部署文件并保留生产配置

继续在服务器：

```bash
cd /www/rkb-domus
cp incoming/candidate/docker-compose.yml docker-compose.yml
cp incoming/candidate/compose.server.yml compose.server.yml
cp incoming/candidate/release.env release.env
cp incoming/candidate/SOURCE_COMMIT SOURCE_COMMIT
```

**保留现有 `.env`、数据卷、数据库名、数据库口令、JWT Secret、加密密钥。** 不重新生成 `.env`，不覆盖 `config/`；上一步发现配置有必要变更时逐项合并。新增必需环境变量按新 `.env.example` 补充，旧变量不要盲目整表替换。

```bash
unset DOMUS_VERSION
dc config --quiet
dc config --images frontend app docreader
dc pull frontend app docreader
```

按 5.4 再次核对三镜像的源码 revision。全部拉取和核对成功后：

```bash
dc start redis
dc up -d --no-build --no-deps docreader app frontend
dc ps
curl -f http://127.0.0.1:18081/health
curl -I http://127.0.0.1:8089/
dc logs --tail=100 app docreader frontend
```

`--no-deps` 避免常规应用更新顺便重建数据库等依赖；数据库仍使用原运行实例。如果更新要求数据库迁移，需要按对应版本说明单独处理。健康检查未通过时继续排障，不恢复用户写入。

验证原账号登录、历史文件读取、样例上传解析、问答与引用、重启后的数据持久化，再结束维护窗口。HTTP 200 不是完整业务验收。

## 7. 失败时回滚

若新应用还未启动，例如拉取失败：恢复备份的 `docker-compose.yml`、`compose.server.yml`、`release.env`、`SOURCE_COMMIT`，必要时恢复配置变更，再用原版本启动。

如果已确认新旧 schema 和数据兼容，可切回旧文件与旧镜像：

```bash
cd /www/rkb-domus
# backup_dir 必须是 6.2 实际生成的那个备份目录。
dc stop frontend app docreader
cp "$backup_dir/docker-compose.yml" docker-compose.yml
cp "$backup_dir/compose.server.yml" compose.server.yml
cp "$backup_dir/release.env" release.env
cp "$backup_dir/SOURCE_COMMIT" SOURCE_COMMIT
unset DOMUS_VERSION
dc start redis
dc up -d --no-build --no-deps docreader app frontend
dc ps
```

如果新版已经迁移 schema 或写入不兼容数据，**只换回镜像不足以回滚**：停止写入，按经过验证的恢复流程还原匹配版本的数据库、文件和 Redis，再启动旧应用。此操作会覆盖备份后的新数据，不在手册中提供一键覆盖生产数据命令。

保留旧版本镜像和备份直到验收结束。不要执行 `docker compose down -v`、删除在用卷或无差别清理旧镜像。

## 8. 常见现象

| 现象 | 检查 |
| --- | --- |
| 工作流没有自动构建镜像 | 这是手动发布流程，推送后要 Run workflow |
| Pull 提示 manifest unknown | 标签是否填写正确、三个构建是否全成功、代理是否已有该标签 |
| GHCR 超慢或断连 | 用代理逐个拉取；代理也不可用时使用源站或转存自有仓库 |
| 新版仍显示旧页面或旧名称 | 镜像 revision、运行中的容器 Image ID、对应部署文件、浏览器缓存 |
| 升级后看到空知识库 | 先停写，检查是否改了项目名、数据库配置或卷名，不急着重新上传 |
| 同名容器或端口冲突 | 原试装仍在运行；保留独立验收端口，核对实际占用后安排切换 |
| 修改密钥后模型配置读不出 | 加密密钥不可随意重新生成，恢复与数据匹配的原密钥 |

## 9. 本手册的验证边界

配套脚本、发布打包命令及 Compose 合并需要通过本地检查，执行结果在交付回复中记录。新标签是否已发布以 Actions 运行结果为准；此手册本身不启动服务器、不触发镜像构建、不迁移生产数据库。

前一轮已知的前端全量测试失败和 Python 环境校验失败见 [命名迁移验证记录](domus-hard-cutover.md)。本次推送不是对全量测试全部通过或目标服务器问答验收的承诺。
