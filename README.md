# Domus Enterprise Knowledge and Query Platform

Domus is a customized enterprise knowledge platform for document management, retrieval and AI-assisted answers.

- [中文说明](README_CN.md)
- [Local development](website-docs/06-development/01-dev-guide.md)
- [Deployment naming and release configuration](website-docs/01-getting-started/02-installation.md)
- [Release, server upgrades and rollback](docs/version-iteration.md)

Owned images are named `domus-app`, `domus-ui`, `domus-docreader` and `domus-sandbox`. Set `DOMUS_IMAGE_PREFIX` to your registry namespace. Source changes alone do not publish images.

Original attribution and third-party notices remain in [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). This branch uses the Domus namespace for modules, configuration, clients and deployment defaults. Existing installations require an explicit migration; legacy aliases are not provided. Historical upstream documentation may describe features removed from this customization.
