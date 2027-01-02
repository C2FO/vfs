# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
### Removed
- **BREAKING CHANGE**: Removed the deprecated `Location.Volume` and `Location.ChangeDir` methods, which are no longer part of `vfs.Location`. Use `Authority().String()` and `NewLocation()` instead ([#236](https://github.com/C2FO/vfs/issues/236), [#260](https://github.com/C2FO/vfs/pull/260)).

### Changed
- **BREAKING CHANGE**: The module path is now `github.com/c2fo/vfs/contrib/backend/dropbox/v2`, and the module requires `github.com/c2fo/vfs/v8`. Update imports of both.

### Fixed
- Synced the `v8` branch with `main` through v7.42.1.

## [[contrib/backend/dropbox/v1.3.4](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.3.4)] - 2027-01-01
### Fixed
- `File.MoveToFile` onto the same file now succeeds and leaves it as it is, like `MoveToLocation`. Previously it returned a `cant_move_folder_into_itself` error. This includes paths that differ only in letter case, which Dropbox can't rename, and two file systems that use the same account ([#454](https://github.com/C2FO/vfs/issues/454)).
- `MoveToLocation` returns `vfs.ErrCopyToNotPossible` for a partly read file whichever `FileSystem` the location belongs to, and moving a new file that has not been uploaded yet onto itself through another `FileSystem` no longer deletes it ([#454](https://github.com/C2FO/vfs/issues/454)).
- Copying or moving a file returns an error when uploading the target fails. Previously the copy reported success, and a move to another account or file system then deleted the source ([#454](https://github.com/C2FO/vfs/issues/454)).

## [[contrib/backend/dropbox/v1.3.3](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.3.3)] - 2027-01-01
### Fixed
- Copying a file onto itself, or moving it to the location it is already in, no longer deletes it. Both now succeed and leave the file unchanged, including when the names differ only in letter case. Copying a file that does not exist onto one that does now returns an error that matches `fs.ErrNotExist` and no longer deletes the existing file ([#453](https://github.com/C2FO/vfs/issues/453)).

## [[contrib/backend/dropbox/v1.3.2](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.3.2)] - 2027-01-01
### Fixed
- `File.Delete` and `Location.DeleteFile` no longer delete a folder and everything in it when the path names a folder. They return an error and delete nothing. Copying a file onto a path that names a folder no longer deletes that folder either. A delete also fails if the file is changed by someone else while it is being deleted. `MoveToLocation` within Dropbox also returns an error for a folder, before copying anything; use `MoveToFile` to move a folder. Each delete now makes one extra request ([#449](https://github.com/C2FO/vfs/issues/449)).
- Deleting a file that does not exist now returns an error that matches `fs.ErrNotExist`.

## [[contrib/backend/dropbox/v1.3.1](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.3.1)] - 2027-01-01
### Fixed
- Using a new `FileSystem` from several goroutines at once no longer races to create its client. Previously this was a data race, and callers could each end up with a different client.

## [[contrib/backend/dropbox/v1.3.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.3.0)] - 2026-11-03
### Added
- `Location` implements `vfs.EntryLister`, so `list.Entries` lists natively: each folder is read with `list_folder` and `list_folder/continue`, only as the listing reaches it, and every file carries its size and server modification time from the listing, so reading them makes no further request. An authentication failure ends the listing after it is reported once, and cancelling the context stops further requests ([#389](https://github.com/C2FO/vfs/issues/389)).

### Fixed
- Uploading or downloading a file whose path contains non-ASCII characters no longer fails. The SDK puts the unescaped path in the `Dropbox-API-Arg` header, which Dropbox requires to be `\uXXXX`-escaped; the client now escapes it, using surrogate pairs above U+FFFF.

## [[contrib/backend/dropbox/v1.2.4](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.2.4)] - 2026-11-03
### Fixed
- Updated core VFS dependency to v7.33.1, which adds the `list.Entries` listing API.

## [[contrib/backend/dropbox/v1.2.3](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.2.3)] - 2026-11-02
### Fixed
- Use `min`, `maps.Copy`, and `any` where `modernize` suggested them ([#391](https://github.com/C2FO/vfs/issues/391)).

## [[contrib/backend/dropbox/v1.2.2](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.2.2)] - 2026-10-26
### Documentation
- Fixed README examples, documented the `VFS_DROPBOX_ACCESS_TOKEN` fallback and `WithMaxSimpleUploadSize`, and corrected the testing instructions.

## [[contrib/backend/dropbox/v1.2.1](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.2.1)] - 2026-10-26
### Documentation
- Automated test coverage (no production code change): `testsuite.RunConformanceTests` and `RunIOTests` now run in ordinary `go test` (no credentials, Docker, or build tag) against an in-process stateful fake of the Dropbox API, for both the simple `upload` path and the chunked `upload_session/*` path, including `list_folder/continue` pagination ([#349](https://github.com/C2FO/vfs/issues/349)).

## [[contrib/backend/dropbox/v1.2.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.2.0)] - 2026-08-28
### Fixed
- Adapted to a breaking API change in `github.com/dropbox/dropbox-sdk-go-unofficial/v6` (v6.0.5 → v6.6.1), which changed `files.FileMetadata.ServerModified` and `files.CommitInfo.ClientModified` / `files.UploadArg.ClientModified` from `time.Time` to `dropbox.DBXTime` (a distinct type with the same underlying representation). `File.LastModified()` and `File.Touch()` now convert between `time.Time` and `dropbox.DBXTime` explicitly.

### Security
- Updated Go version to 1.26.7 per the Go version policy in AGENTS.md ([#352](https://github.com/C2FO/vfs/issues/352)).
- Updated core VFS dependency to v7.27.0.
- Updated dependencies via `go get -u -t ./...` + `go mod tidy`, including `github.com/dropbox/dropbox-sdk-go-unofficial/v6` v6.0.5 → v6.6.1.

## [[contrib/backend/dropbox/v1.1.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fdropbox%2Fv1.1.0)] - 2026-06-18
### Security
- Updated core VFS dependency to v7.19.0

## [contrib/backend/dropbox/v1.0.1] - 2026-03-06
### Security
- Updated to Go 1.25.7
- Updated core VFS dependency to v7.15.0
- Updated dependencies

## [contrib/backend/dropbox/v1.0.0] - 2026-01-30
### Added
- Initial commit of dropbox community-contributed backend.
