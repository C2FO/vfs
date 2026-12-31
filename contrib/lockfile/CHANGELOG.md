# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed
- **BREAKING CHANGE**: The module path is now `github.com/c2fo/vfs/contrib/lockfile/v2`, and the module requires `github.com/c2fo/vfs/v8`. Update imports of both.

## [[contrib/lockfile/v1.3.1](https://github.com/C2FO/vfs/releases/tag/contrib%2Flockfile%2Fv1.3.1)] - 2026-10-26
### Documentation
- Clarified in the README which parts of locking are atomic, updated the S3 consistency notes, and fixed examples that did not compile.

## [[contrib/lockfile/v1.3.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Flockfile%2Fv1.3.0)] - 2026-08-28
### Security
- Updated Go version to 1.26.7 per the Go version policy in AGENTS.md ([#352](https://github.com/C2FO/vfs/issues/352)).
- Updated core VFS dependency to v7.27.0.
- Updated dependencies via `go get -u -t ./...` + `go mod tidy`.

## [[contrib/lockfile/v1.2.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Flockfile%2Fv1.2.0)] - 2026-06-18
### Security
- Updated core VFS dependency to v7.19.0

## [contrib/lockfile/v1.1.1] - 2026-03-06
### Security
- Updated to Go 1.25.7
- Updated core VFS dependency to v7.15.0
- Updated dependencies

## [contrib/lockfile/v1.1.0] - 2025-10-07
### Security
- Update go form 1.23 to 1.24
- Update dependencies
### Fixed
- lockfile_test.go was using its own package namespace which required importing lockfile (and did so incorrectly reference v7 (which doesn't apply to contrib packages).

## [contrib/lockfile/v1.0.1] - 2025-09-16
### Fixed
- Use more appropriate unit test assertion patterns where possible.
- Minor whitespace cleanup.
- Enabled tagliatelle golangci-lint linter and fix associated issues.

## [contrib/lockfile/v1.0.0] - 2025-08-04
### Added
- Initial commit of lockfile.
