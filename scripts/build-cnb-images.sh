#!/usr/bin/env bash
set -euo pipefail

: "${CNB_DOCKER_REGISTRY:?Run this script in CNB}"
: "${CNB_REPO_SLUG_LOWERCASE:?Run this script in CNB}"
commit=$(git rev-parse HEAD)
short_commit=${commit:0:8}
version=$(tr -d '\r\n' < VERSION)
image_repo="${CNB_DOCKER_REGISTRY}/${CNB_REPO_SLUG_LOWERCASE}"
build_time=$(date -u '+%Y-%m-%d %H:%M:%S UTC')

for component in ui app docreader; do
    context=.
    dockerfile="docker/Dockerfile.${component}"
    args=(--build-arg "VERSION_ARG=$version" --build-arg "COMMIT_ID_ARG=$short_commit")
    if [ "$component" = ui ]; then
        context=frontend
        dockerfile=frontend/Dockerfile
        args+=(--build-arg "VITE_FRONTEND_COMMIT=$short_commit" --build-arg NPM_REGISTRY=https://registry.npmmirror.com)
    elif [ "$component" = app ]; then
        args+=(--build-arg "BUILD_TIME_ARG=$build_time" --build-arg WITH_ANYDOC=1 --build-arg GOPROXY_ARG=https://goproxy.cn,direct)
    fi
    docker buildx build --platform linux/amd64 --push \
        --label "org.opencontainers.image.revision=$commit" \
        --label "org.opencontainers.image.source=https://cnb.cool/$CNB_REPO_SLUG_LOWERCASE" \
        --cache-from "type=registry,ref=$image_repo:cache-$component" \
        --cache-to "type=registry,ref=$image_repo:cache-$component,mode=max" \
        --tag "$image_repo:$component-domus-oidc-$short_commit" \
        --tag "$image_repo:$component-domus-oidc" \
        "${args[@]}" --file "$dockerfile" "$context"
done
printf 'Published commit %s for linux/amd64\n' "$commit"
printf '%s\n' "$image_repo:ui-domus-oidc-$short_commit" "$image_repo:app-domus-oidc-$short_commit" "$image_repo:docreader-domus-oidc-$short_commit"
