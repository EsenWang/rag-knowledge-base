# Domus 기업 지식 관리 및 데이터 질의 플랫폼

Domus는 기업 문서 관리, 지식 검색 및 근거를 제시하는 AI 답변을 위한 맞춤형 플랫폼입니다.

- [English](README.md) · [简体中文](README_CN.md) · [日本語](README_JA.md) · 한국어
- [로컬 개발 안내](website-docs/06-development/01-dev-guide.md)
- [배포 및 릴리스 설정](website-docs/01-getting-started/02-installation.md)

## 개발 및 배포

프런트엔드는 Vite, 백엔드는 Go/Air 개발 모드로 실행합니다. 개발 중 코드를 수정할 때마다 Docker 이미지를 다시 빌드할 필요는 없습니다.

배포 이미지 이름은 `domus-app`, `domus-ui`, `domus-docreader`, `domus-sandbox`입니다. 레지스트리는 `DOMUS_IMAGE_PREFIX`로 지정합니다. 소스 변경만으로 이미지가 게시되지는 않습니다.

## 맞춤형 버전의 범위

지식 베이스, 채팅, 에이전트 및 공통 실행 기능을 유지하며 공유 공간 관리, 자동화, 별도 도구 상자 화면과 일부 연동 메뉴는 제거했습니다. 과거 문서의 기능 목록이 현재 제공 범위와 일치하지 않을 수 있습니다.

## 라이선스 및 호환성

원저작자 및 타사 구성 요소의 라이선스 정보는 [LICENSE](LICENSE)와 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)를 참조하세요. 실제 모듈 경로, 기존 데이터 식별자 및 호환 설정 키는 변경하지 않았습니다.
