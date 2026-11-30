# Domus 企业知识库与问数平台

面向企业文档管理、知识检索与智能问答的客户部署版本。当前仓库为 Domus 定制源码，浏览器标题、登录及侧栏品牌、构建产物和发布镜像采用 Domus 命名。

## 源码与本地开发

```bash
git clone git@github.com:EsenWang/rag-knowledge-base.git
cd rag-knowledge-base
```

当前开发方式是前端 Vite、后端 Go/Air，基础设施使用 Docker。首次环境配置及启动说明见 [本地开发指南](website-docs/06-development/01-dev-guide.md)。不需要每次修改都重建 Docker 镜像。

## 部署与镜像命名

日常修改、推送、Actions 打包、服务器更新及回滚，按 [版本迭代操作手册](docs/version-iteration.md) 执行。当前发布入口为 **Publish Domus to GHCR**，推送后手动选择唯一版本标签构建。

见 [Domus 部署命名与发布说明](website-docs/01-getting-started/02-installation.md)。镜像使用 `domus-app`、`domus-ui`、`domus-docreader`、`domus-sandbox`；仓库前缀由 `DOMUS_IMAGE_PREFIX` 指定。配置改名不代表镜像已经构建或发布。

客户可见平台名称为 **Domus 企业知识库与问数平台**。当前版本已移除共享空间管理、自动化、工具箱独立页面及部分上游集成入口；保留知识库、聊天、智能体及其共用运行能力。上游历史文档中的功能列表不等同于本定制版的交付范围。

## 命名与许可

原作者与第三方的许可、版权及来源说明保留于 [LICENSE](LICENSE) 和 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。本分支的代码模块、配置、客户端、资源协议与部署默认名称统一使用 Domus，不提供旧名称兼容入口。已有部署升级前请先备份并按 [命名迁移说明](docs/domus-hard-cutover.md) 迁移。
