# Domus namespace cutover

The selected design is a hard cutover to Domus without brand compatibility aliases.

- Use `github.com/EsenWang/rag-knowledge-base` for the main Go module and matching submodules, imports, protobuf package metadata and linker symbols.
- Use `DOMUS_*` configuration keys, `domus` client commands and local paths, `domus://` durable references, and the Domus embed API.
- Rename owned source paths, package metadata, deployment defaults, workflow references and documentation together. Keep the existing four-color logo assets.
- Preserve original license notices and real external service hosts. Do not invent registry artifacts, release checksums, support addresses or documentation domains.
- Preserve pre-existing edits in a private worktree snapshot. Keep local deployment values intact while changing environment keys; migrate persistent data separately with a reviewed, deployment-specific procedure.
- Verify source generation, Go tests/build, CLI tests/vet, frontend tests/build, configuration syntax and the remaining search matches. Report baseline failures separately from regressions.

See [the cutover guide](../domus-hard-cutover.md) for the configuration and data migration sequence. No image publication or live data migration is part of this source-only change.
