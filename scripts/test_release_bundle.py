#!/usr/bin/env python3
"""Verify a release bundle without pulling images or starting containers."""

import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile


def verify(bundle):
    required = (
        "docker-compose.yml", "compose.server.yml", "prepare-config.sh",
        "release.env", "SOURCE_COMMIT", "config/config.yaml", "VERSION_ITERATION.md",
    )
    for relative in required:
        assert (bundle / relative).is_file(), f"Missing release file: {relative}"
    assert not (bundle / ".env").exists(), "Release must not contain deployment credentials"
    metadata = dict(
        line.split("=", 1)
        for line in (bundle / "release.env").read_text().splitlines()
        if line and not line.startswith("#")
    )
    version = metadata["DOMUS_VERSION"]
    source = (bundle / "SOURCE_COMMIT").read_text().strip()
    assert len(source) == 40 and all(c in "0123456789abcdef" for c in source)
    if os.environ.get("GITHUB_SHA"):
        assert source == os.environ["GITHUB_SHA"], "Source commit does not match the build"

    with tempfile.TemporaryDirectory(prefix="domus-release-check-") as temporary:
        work = Path(temporary) / "bundle"
        shutil.copytree(bundle, work)
        environment = os.environ.copy()
        environment.pop("DOMUS_VERSION", None)
        environment.update(FRONTEND_PORT="8089", APP_PORT="127.0.0.1:18081")
        subprocess.run(["bash", "prepare-config.sh"], cwd=work, env=environment, check=True)
        before = (work / ".env").read_bytes()
        assert stat.S_IMODE((work / ".env").stat().st_mode) == 0o600
        credentials = dict(line.split("=", 1) for line in before.decode().splitlines())
        assert len(credentials["SYSTEM_AES_KEY"]) == 32
        assert len(set(credentials[key] for key in (
            "DB_PASSWORD", "REDIS_PASSWORD", "JWT_SECRET", "SYSTEM_AES_KEY",
        ))) == 4
        repeated = subprocess.run(
            ["bash", "prepare-config.sh"], cwd=work, env=environment, capture_output=True,
        )
        assert repeated.returncode != 0 and (work / ".env").read_bytes() == before

        compose = [
            "docker", "compose", "-p", "domus", "--env-file", ".env",
            "--env-file", "release.env", "-f", "docker-compose.yml",
            "-f", "compose.server.yml", "config", "--format", "json",
        ]
        owner = metadata["DOMUS_IMAGE_PREFIX"].removeprefix("ghcr.io/")
        for prefix in (metadata["DOMUS_IMAGE_PREFIX"], "ghcr.nju.edu.cn/" + owner):
            environment["DOMUS_IMAGE_PREFIX"] = prefix
            result = subprocess.check_output(compose, cwd=work, env=environment, text=True)
            config = json.loads(result)
            for service, suffix in (("frontend", "ui"), ("app", "app"), ("docreader", "docreader")):
                assert config["services"][service]["image"] == f"{prefix}/domus-{suffix}:{version}"
            for volume in ("postgres-data", "data-files", "redis-data"):
                assert config["volumes"][volume]["name"] == "domus_" + volume
            assert "Domus-network" in config["networks"]
            for service in ("postgres", "redis", "docreader"):
                assert not config["services"][service].get("ports")
            app_port = config["services"]["app"]["ports"][0]
            assert app_port["host_ip"] == "127.0.0.1" and app_port["published"] == "18081"
            assert config["services"]["frontend"]["ports"][0]["published"] == "8089"
            print(f"Image mapping and persistent volumes: PASS ({prefix})")
    print("Release files, credential protection and Compose validation: PASS")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve())
