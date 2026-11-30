# Domus 部署命名与发布说明

源码修改、推送、镜像构建和服务器部署是独立步骤。日常操作按 [版本迭代操作手册](version-iteration.md) 执行。

## 名称约定

|对象|新名称|
|---|---|
|平台|Domus 企业知识库与问数平台|
|后端程序|Domus|
|Docker 镜像|domus-app、domus-ui、domus-docreader、domus-sandbox|
|Compose 容器/网络|Domus-* / Domus-network|
|Helm Chart|domus|
|Lite 程序/压缩包前缀|Domus-lite|
|桌面应用|Domus Lite|
|systemd 单元|domus-lite.service、domus.service、domus-firstboot.service|
|嵌入 SDK|domus-widget.js；window.Domus|

本分支采用命名硬切换，只提供 Domus 配置和入口；已有部署需要按 [命名迁移说明](domus-hard-cutover.md) 核对持久化状态，源码修改不会自动迁移物理数据。

## 镜像仓库与版本

Compose 镜像格式为 `${DOMUS_IMAGE_PREFIX:-domus-local}/domus-app:${DOMUS_VERSION:-latest}`，其他组件对应替换后缀。默认 domus-local 用于本地源码构建，不代表已存在公开镜像。

GitHub Actions 使用 **Publish Domus to GHCR** 手动发布流程，构建三个核心 `linux/amd64` 镜像并生成匹配的部署包。服务端使用固定标签；GHCR 登录使用工作流临时 `GITHUB_TOKEN`，不需要 Docker Hub 凭据。

Linux x86_64 交付需明确构建 linux/amd64。品牌名与 Windows/macOS 构建主机不会自动保证目标架构。当前工作仅调整命名，尚未执行生产镜像兼容验证。

## 当前本地开发

继续使用原有 Go/Air 与 Vite 开发入口。本机私有覆盖配置用于原有开发环境，不随生产部署包分发。生产使用发行包内的 `docker-compose.yml` 和 `compose.server.yml`。

不要在未准备新镜像和回滚计划前直接重建基础设施。现有 Helm release 的名称、PVC 与存储挂载不应通过简单改名迁移；本次 Helm 命名用于新部署，已有集群升级需先检查资源名称差异。

## 产物与安装脚本

Makefile、Dockerfile、Lite/桌面打包脚本及 release-lite workflow 已同步新程序名。Homebrew Formula 是未发布模板；未来发布时脚本从实际 Domus 发行包读取 SHA256 后生成可安装的 Formula。本次未执行安装与发布。

Go 模块、CLI、协议和自有包标识已采用当前仓库及 Domus 名称。原始许可通知及真实上游托管服务地址保留。客户交付入口以本页和仓库主 README 为准。

## 验证与回滚

验证范围包括配置解析、脚本语法、相关测试及源码编译；不执行镜像构建、打包、推送、数据库迁移或数据删除。早期品牌审计记录只代表当时状态，当前迁移边界以命名迁移说明为准。

代码回滚与服务器数据回滚分别处理。修改前快照保存在本机仓库之外；服务器升级备份及回滚步骤见版本迭代手册。不要将本地快照或私有配置提交到仓库。
