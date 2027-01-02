# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
### Removed
- **BREAKING CHANGE**: Removed the deprecated `Volume` and `ChangeDir` methods from the `vfs.Location` interface and all core backends. Use `Authority().String()` instead of `Volume()`, and `NewLocation()` instead of `ChangeDir()` ([#236](https://github.com/C2FO/vfs/issues/236), [#260](https://github.com/C2FO/vfs/pull/260)).

### Changed
- **BREAKING CHANGE**: The module path is now `github.com/c2fo/vfs/v8`. Update imports from `github.com/c2fo/vfs/v7`.

### Fixed
- CI workflows now run on pull requests that target the `v8` branch.
- CHANGELOG validation in CI now compares against the pull request's base branch instead of always comparing against `main`.
- The pre-commit CHANGELOG check on the `v8` branch now compares against `v8` instead of `main`, so a missing entry is caught before CI. The hook also works from linked worktrees and on commits that touch several modules ([#442](https://github.com/C2FO/vfs/issues/442)).
- Synced the `v8` branch with `main` through v7.42.1, bringing in the fixes released since v7.41.0.

### Documentation
- Documented that versions tagged from the `v8` development branch must be prereleases.

## [[v7.42.1](https://github.com/C2FO/vfs/releases/tag/v7.42.1)] - 2027-01-01
### Fixed
- `sftp`: connecting without a port, e.g. `sftp://user@host/`, now uses port 22. Previously it always failed with `too many colons in address`, as did connecting to an IPv6 address.

## [[v7.42.0](https://github.com/C2FO/vfs/releases/tag/v7.42.0)] - 2027-01-01
### Added
- `azure`: `BlobProperties` includes the blob's `ETag` ([#454](https://github.com/C2FO/vfs/issues/454)).

### Fixed
- `mem`, `s3`, `gs`, `azure`, `sftp`: moving a file onto itself no longer deletes it. The move succeeds and leaves the file as it is ([#454](https://github.com/C2FO/vfs/issues/454)).
- `sftp`: copying a file onto itself no longer truncates it ([#454](https://github.com/C2FO/vfs/issues/454)).
- `sftp`: moving a file that doesn't exist onto one that does no longer deletes the target before failing ([#454](https://github.com/C2FO/vfs/issues/454)).
- `sftp`: two files count as being on the same server when they use the same login, including one set with `Options.Username`, and when their hosts differ only in letter case or one leaves out the default port. Moves between different logins on one host now copy and delete instead of renaming with the source's login ([#454](https://github.com/C2FO/vfs/issues/454)).
- `s3`, `azure`: copying or moving a file to another server or storage account that uses the same credentials now writes to that server. Previously the copy ran on the source's server, and a move then deleted the source. Two custom clients that don't reveal their server are also copied by streaming unless they are the same client ([#454](https://github.com/C2FO/vfs/issues/454)).
- `sftp`: copying a file that has been partly read returns `vfs.ErrCopyToNotPossible`, as does moving it to another server or login. Previously only the rest of the file was copied, and a move then deleted the source ([#454](https://github.com/C2FO/vfs/issues/454)).
- `gs`: moving a missing file onto itself returns an error that matches `vfs.ErrNotExist` ([#454](https://github.com/C2FO/vfs/issues/454)).
- `ftp`: moving a missing file to a path on the same server returns an error that matches `fs.ErrNotExist` ([#454](https://github.com/C2FO/vfs/issues/454)).
- `os`: moving a file onto itself closes both handles, and a rename that fails on Windows with `Access is denied` no longer falls back to copying the file over itself ([#454](https://github.com/C2FO/vfs/issues/454)).
- `backend/testsuite`: `RunFileTests` checks these cases, so a third-party backend that loses a file this way now fails the suite.

## [[v7.41.5](https://github.com/C2FO/vfs/releases/tag/v7.41.5)] - 2027-01-01
### Fixed
- The prenup lint task passes `--allow-parallel-runners`, so a commit that touches several modules no longer fails with `parallel golangci-lint is running` ([#442](https://github.com/C2FO/vfs/issues/442)).

## [[v7.41.4](https://github.com/C2FO/vfs/releases/tag/v7.41.4)] - 2027-01-01
### Fixed
- `s3`, `gs`, `azure`: using a new `FileSystem` from several goroutines at once no longer races to create its client. Previously this was a data race, and callers could each end up with a different client.

## [[v7.41.3](https://github.com/C2FO/vfs/releases/tag/v7.41.3)] - 2027-01-01
### Fixed
- `gs`, `azure`: `delete.WithAllVersions()` now deletes a file's older versions when its live version is already gone, for example when retrying after an earlier attempt failed part way. Previously it returned a not-found error and left them behind. A file with no versions at all still returns that error.

## [[v7.41.2](https://github.com/C2FO/vfs/releases/tag/v7.41.2)] - 2027-01-01
### Fixed
- The prenup changelog check mounts the checkout and the shared git directory at their host paths, so `releasegen validate` can open a linked worktree ([#442](https://github.com/C2FO/vfs/issues/442)).

## [[v7.41.1](https://github.com/C2FO/vfs/releases/tag/v7.41.1)] - 2027-01-01
### Fixed
- `delete.WithAllVersions()` now only acts on the file being deleted, not on every object whose name starts with its name. On `gs` this deleted other files (e.g. deleting `a.txt` also deleted `a.txt.bak`); `s3` and `azure` sent delete requests for other files' version IDs ([#438](https://github.com/C2FO/vfs/issues/438)).
- `s3`: `delete.WithAllVersions()` now removes all versions when there is more than one page of them, and also removes the file's delete markers ([#438](https://github.com/C2FO/vfs/issues/438)).

## [[v7.41.0](https://github.com/C2FO/vfs/releases/tag/v7.41.0)] - 2026-12-10
### Security
- Updated indirect dependency `github.com/klauspost/compress` from v1.19.2 to v1.20.2 in `testcontainers` to resolve GHSA-fpmh-frq8-7rj8 ([#425](https://github.com/C2FO/vfs/pull/425)).

## [[v7.40.3](https://github.com/C2FO/vfs/releases/tag/v7.40.3)] - 2026-12-10
### Fixed
- Added explicit least-privilege `GITHUB_TOKEN` `permissions` blocks to `.github/workflows/go.yml` and `.github/workflows/go-test-coverage.yml` to resolve CodeQL `actions/missing-workflow-permissions` alerts ([#423](https://github.com/C2FO/vfs/issues/423)).

## [[v7.40.2](https://github.com/C2FO/vfs/releases/tag/v7.40.2)] - 2026-12-09
### Fixed
- CodeQL code scanning now runs through GitHub's org-managed default setup instead of `.github/workflows/codeql.yml`, which is deleted.

## [[v7.40.1](https://github.com/C2FO/vfs/releases/tag/v7.40.1)] - 2026-12-07
### Documentation
- `s3`: point the AWS SDK for Go v2 link in `docs/s3.md` at the current developer guide; the old `aws.github.io/aws-sdk-go-v2/docs/` page returns 404.

## [[v7.40.0](https://github.com/C2FO/vfs/releases/tag/v7.40.0)] - 2026-12-07
### Added
- `sftp`: the default key exchange list now offers the hybrid post-quantum exchange `mlkem768x25519-sha256` (ML-KEM, NIST FIPS 203) first, ahead of `curve25519-sha256`. Servers that do not support it negotiate the same exchanges as before, and `Options.KeyExchanges` still replaces the default list.

## [[v7.39.0](https://github.com/C2FO/vfs/releases/tag/v7.39.0)] - 2026-11-30
### Security
- Updated indirect dependencies `go.opentelemetry.io/otel/sdk` and `go.opentelemetry.io/otel/trace` to v1.47.0 (including `testcontainers`) to resolve GHSA-q7gw-24fr-5p69 (CVE-2026-128085).

## [[v7.38.0](https://github.com/C2FO/vfs/releases/tag/v7.38.0)] - 2026-11-24
### Added
- `azure`: opt-in streaming writes that skip the local temporary file via `newfile.WithStreamingWrite()`, `newfile.WithWriteBuffer()`, and the new `DisableWriteBuffer` field on `azure.Options`, matching `s3` and `gs`. With the buffer off, `Seek` or `Read` after `Write`, and `Write` after `Seek` or `Read`, return `vfs.ErrWriteBufferDisabled` until `Close`. `azure.File` now implements `utils.SequentialWriter` and `utils.WriteAborter`, and `azure/types.BlobStreamer` (`UploadStream` and `DownloadRange`, implemented by `*azure.DefaultClient`) enables streaming uploads and range downloads without changing `azure/types.Client` ([#414](https://github.com/C2FO/vfs/issues/414)).

### Fixed
- `azure`: `Read` and `Seek` now stream from Azure Blob Storage using byte-range requests instead of downloading the entire blob into a local temporary file first (including during `CopyToLocation` and `CopyToFile` seek validation), `Close` and local write-buffer error paths now remove temporary files from disk instead of leaking them in `/tmp` and abandon in-flight uploads without committing partial blobs, `CopyToLocation` and cross-auth `CopyToFile` propagate only `newfile.WithContentType` without leaking `WithWriteBuffer` or `WithStreamingWrite`, and `json.Marshal` on `azure.Options` no longer fails on the deprecated `RetryFunc` field ([#414](https://github.com/C2FO/vfs/issues/414)).

## [[v7.37.1](https://github.com/C2FO/vfs/releases/tag/v7.37.1)] - 2026-11-24
### Fixed
- `mem`: `File.CopyToLocation` and `File.MoveToLocation` now resolve the destination through the target `Location.NewFile` instead of inspecting `fsMap` directly (fixing same-path copies to other backends, filesystems, or volumes overwriting the source file, and avoiding reading the target map under the source filesystem's lock), and `File.CopyToFile` no longer clears a `mem` target's stored bytes before `Close` commits ([#413](https://github.com/C2FO/vfs/issues/413)).

## [[v7.37.0](https://github.com/C2FO/vfs/releases/tag/v7.37.0)] - 2026-11-24
### Added
- `utils.WriteAborter` and `utils.AbortWrite` so callers streaming into an `s3` or `gs` file can abandon an in-flight upload when a source read fails before `Close`, preventing a deferred `Close` from committing a partial object; `s3.File` and `gs.File` implement `AbortWrite`.

### Fixed
- `s3`, `gs`: `utils.TouchCopyBuffered` and `mem.File.CopyToFile` now abort any active upload on the target file when a copy fails mid-stream, preventing deferred `Close` calls from committing truncated objects or leaking upload goroutines, and `BeginSequentialWrite` is now safe when nested ([#412](https://github.com/C2FO/vfs/issues/412)).
- `s3`, `gs`: `Read` and `Seek` after a latched write error now fail with that error instead of reading stale remote data or opening an HTTP reader that `Close` would leak, and `cleanupTempFile` removes and clears the temporary file handle even when closing the handle fails ([#412](https://github.com/C2FO/vfs/issues/412)).
- `gs`: `File` now cancels its per-write context on `Close` and removes any local temporary file when `Write` or `Close` fails ([#412](https://github.com/C2FO/vfs/issues/412)).
- `gs`: `File.CopyToFile` no longer clears the target file's `NewFileOption`s when the source file has none, and now honors target `newfile.WithContentType` (falling back to source `newfile.WithContentType`) on both native and cross-auth copies.

## [[v7.36.0](https://github.com/C2FO/vfs/releases/tag/v7.36.0)] - 2026-11-23
### Added
- `s3`, `gs`: opt-in streaming writes that skip the local temporary file. `newfile.WithStreamingWrite()` does it for one file, `newfile.WithWriteBuffer()` turns the buffer back on for one file (the last of the two wins), and the new `DisableWriteBuffer` field on `s3.Options` and `gs.Options` does it for a whole filesystem. With the buffer off, `Seek` or `Read` after `Write`, and `Write` after `Seek` or `Read`, return the new `vfs.ErrWriteBufferDisabled` until `Close`. The default behavior is unchanged ([#412](https://github.com/C2FO/vfs/issues/412)). `utils.SequentialWriter` and `utils.BeginSequentialWrite` let copy helpers hint one sequential write to files that stage writes locally; `s3.File` and `gs.File` implement it.

### Fixed
- `s3`: `Close` now reports the upload error when the upload failed before any `Write` succeeded, instead of waiting about 5 seconds and returning a misleading "failed to find file" ([#412](https://github.com/C2FO/vfs/issues/412)).
- `s3`, `gs`: copies and moves into `s3` or `gs` from another backend or account, and `s3` `File.Touch` on a missing object, no longer write a local temporary file, so they no longer need local disk as large as the object. `s3` `Touch` now uploads the empty object directly and no longer flushes or resets pending writes on the same `File` ([#412](https://github.com/C2FO/vfs/issues/412)).
- `s3`, `gs`: when the local temporary file cannot be created or written (for example, a full disk), the upload is now abandoned and the temp file removed, `Close` returns the error instead of committing a truncated object, the error suggests `newfile.WithStreamingWrite()` or `DisableWriteBuffer`, and any open read stream is closed ([#412](https://github.com/C2FO/vfs/issues/412)).

## [[v7.35.0](https://github.com/C2FO/vfs/releases/tag/v7.35.0)] - 2026-11-12
### Added
- `iofs`: a new package whose `New(loc)` presents any `vfs.Location` as a read-only `io/fs.FS` that also implements `fs.StatFS`, `fs.ReadDirFS`, `fs.ReadFileFS` and `fs.SubFS`, so locations work with `http.FileServerFS`, `template.ParseFS`, `fs.WalkDir` and `fs.Glob`. It lists through `list.Entries`, and passes `testing/fstest.TestFS` on the `mem`, `os`, `sftp`, `ftp`, `gs`, `azure` and `s3` backends ([#408](https://github.com/C2FO/vfs/issues/408)).

### Fixed
- `mem`: closing a file that was only read or seeked no longer writes its buffered contents back, which could discard changes made through another handle, resurrect a deleted file, and update `LastModified`.

## [[v7.34.2](https://github.com/C2FO/vfs/releases/tag/v7.34.2)] - 2026-11-12
### Fixed
- `ftp`: `File.Seek` with `io.SeekEnd` now positions at `size + offset`, as `io.Seeker` requires, instead of `size - offset`. A negative offset moves back from the end, a positive offset seeks past it, and a resulting negative position returns an error ([#407](https://github.com/C2FO/vfs/issues/407)).

## [[v7.34.1](https://github.com/C2FO/vfs/releases/tag/v7.34.1)] - 2026-11-12
### Fixed
- `gs`: `File.Read` now advances the cursor by bytes returned together with `io.EOF`, so `Seek(0, io.SeekCurrent)` after reading to the end reports the file size, and a `Write` after reading to the end continues at the end of the object instead of overwriting from the start ([#406](https://github.com/C2FO/vfs/issues/406)).

## [[v7.34.0](https://github.com/C2FO/vfs/releases/tag/v7.34.0)] - 2026-11-05
### Security
- Updated the indirect dependency `github.com/go-jose/go-jose/v4` to v4.1.6 to resolve Dependabot advisories GHSA-vvm8-gf78-28g4, GHSA-4w3g-jfj2-cw2q and GHSA-mgcc-cww5-fp2q, in the core and `testcontainers` modules.

## [[v7.33.1](https://github.com/C2FO/vfs/releases/tag/v7.33.1)] - 2026-11-02
### Fixed
- Internal code cleanup with no behavior change: use Go 1.26 `new`, `min`/`max`, `errors.AsType`, `strings.CutSuffix`, `strings.SplitSeq`, and `sync.WaitGroup.Go` where the `modernize` analyzer suggested them, including in the integration test files. `utils.Ptr` stays exported and unchanged for callers. `modernize` is now enabled in `.golangci.yml` ([#391](https://github.com/C2FO/vfs/issues/391)).

## [[v7.33.0](https://github.com/C2FO/vfs/releases/tag/v7.33.0)] - 2026-11-02
### Added
- `backend/testsuite`: `RunListingTests`, a conformance suite for `vfs.EntryLister` that `RunConformanceTests` runs for any backend that lists natively. `ConformanceOptions` gains `CreateEmptyDirectory` (which also creates the fixture's directories, with `os.MkdirAll` semantics), `RemoveDirectory` and `ListModTimeTolerance`. The suite checks that files can be read from inside the listing loop and after leaving it early.
- `azure/types`: the optional `BlobLister` and `BlobPager` interfaces, which a `Client` implements to support native listing. `Client` is unchanged, so existing implementations keep working; one that does not implement `BlobLister` is listed through `Location.List` and `ListByPrefix`, like any location without native listing. The default client implements it.
- `mem` and `os` backends implement `vfs.EntryLister`. `mem` lists a snapshot taken when iteration starts; `os` reads one directory at a time and reports symbolic links as `fs.ModeSymlink` entries without following them.
- `vfs.Entry`, the result type of the streaming listing API (#389): an `fs.DirEntry` that carries a file or directory's relative path, listed size and modification time, mode and backend-native object, with lazy `Info()` / `InfoContext()` and resolution to a `vfs.File` or `vfs.Location`. Backends build entries with `vfs.NewFileEntry` and `vfs.NewDirEntry`.
- `vfs.EntryLister`, an optional interface a `vfs.Location` can implement to list its contents natively as an `iter.Seq2[vfs.Entry, error]`.
- `options.ListOption`, the marker interface for listing options.
- `list` package, with the listing options `Prefix`, `Recursive`, `MaxDepth`, `FilesOnly`, `DirsOnly`, `StartAfter`, `After`, `Limit`, `Glob`, `Match`, `Filter`, `FilterContext`, `DirFilter` and `DirFilterContext`. `list.ParseQuery` validates them (errors match `list.ErrInvalidOption`) and `list.OrderKey` defines the byte-order key listings are ordered by.
- `list.WalkDirs` and `list.FlatKeys`, the shared engines a backend uses to implement `vfs.EntryLister`: `WalkDirs` for backends that list one directory at a time and `FlatKeys` for object stores. Both guarantee byte order, apply the listing window (prefix, depth, `StartAfter`), prune with `DirFilter`, synthesize directories, report keys that cannot be represented as non-fatal `fs.ErrInvalid` errors, and stop retrying once the context is done.
- `list.Entries`, the streaming listing: it validates options, uses a location's native listing when it implements `vfs.EntryLister`, applies every option again to what a backend yields, and otherwise falls back to `Location.List()` and `ListByPrefix()` for files only (options that need directories report `errors.ErrUnsupported`). Errors are `*fs.PathError` values with Op `list`, and an unreadable subdirectory is reported with its entry while the listing continues.
- `list.Native`, which a backend's `ListEntries` returns: it parses the options, reports invalid ones as a `*fs.PathError`, and runs the listing with the `Query`. Options `list.Entries` already parsed are not parsed again.
- `list.Collect`, `list.TopN` and the comparators `list.ByName`, `list.BySize` and `list.ByModTime` for gathering and ranking listings.
- A "Listing" section in the README.

### Deprecated
- `vfs.Location.List`, `ListByPrefix` and `ListByRegex` are deprecated in favor of `list.Entries` (with `list.FilesOnly`, `list.Prefix` and `list.Match`). They keep working and are not removed in v7. `RunLocationTests` still verifies them. The README has a migration table.

### Performance
- `sftp` backend implements `vfs.EntryLister`: a listing reads one directory at a time with `ReadDir`, only as the listing reaches it, and carries each file's size, modification time and mode from the directory read. The connection is held only during each read, so a slow caller does not keep it busy. Symbolic links are listed, not followed.
- `ftp` backend implements `vfs.EntryLister`: a listing reads one directory at a time, completely, before yielding its entries, so the connection is free while the caller works on an entry, and carries each file's size and modification time from the listing. Symbolic links are listed, not followed.
- `gs` backend implements `vfs.EntryLister`: a listing reads one object iterator, which requests a page of up to 1,000 objects only when the listing needs more, and carries each file's size and modification time from the listing.
- `azure` backend implements `vfs.EntryLister`: a listing requests a page of up to 1,000 blobs at a time, only as entries are consumed, and carries each file's size and modification time from the listing. A non-recursive listing is a hierarchy listing and a recursive listing is a flat one.
- `s3` backend implements `vfs.EntryLister`: a listing makes one `ListObjectsV2` request per 1,000 keys, only as entries are consumed, and carries each file's size and modification time from the listing so reading them makes no `HeadObject` request.
- `list.FlatKeys` no longer requests the keys inside a directory a recursive listing skips because of `MaxDepth`, `DirFilter` or a `Glob` containing "/": a page that ends inside such a directory is followed by one that starts after it, with the new `PageRequest.Seek` set. A recursive listing whose `MaxDepth` stops one level inside the directory of its prefix, such as `Glob("logs/*.gz")`, is now delimited. On `s3` and `gs`, such a listing makes requests in proportion to the keys it yields plus the directories it skips, so `Glob("*/manifest.json")` no longer reads every key in the bucket; `gs` starts a new object iterator to seek. `azure` cannot start a listing after a key, so it still reads the skipped blobs.

### Fixed
- `list` package: a `Glob` now matches segment by segment, so no wildcard or character class matches a `/` (`a[^x]b` no longer fails to match `ayb`) and a pattern's slash count is the depth of its matches.
- `list` package: when every remaining entry is rejected by a filter, a canceled context is now reported instead of the listing silently running to the end, and `Entry.InfoContext` stops issuing requests once its context is canceled.
- `list` package: a connection failure while reading a subdirectory now ends the listing with an error instead of reporting every remaining directory as failed. `sftp` and `ftp` report a lost session this way.
- `azure` backend: a listing now uses the `Options.RetryFunc` when one is configured, as the rest of the backend does.
- `gs` backend: a listing now retries with the configured `WithRetryer`. The object iterator keeps returning the error it failed with, so a failed page is retried by starting a new iterator at the listing's cursor instead of retrying each object read.
- `list` package: a `Glob` whose segments are not valid patterns on their own, such as `a\/b` or `[/]`, is now rejected by `ParseQuery` with `path.ErrBadPattern` instead of failing part-way through the listing.
- `azure` backend: `FileSystem.Client` no longer caches a client that failed to build. After a credential error, the next call returned a nil client with no error, and using it panicked; now every call returns the error.
- `mem` backend: `Location.NewFile` no longer reads the file map without the lock, and `Location.DeleteFile` now changes a file's existence under that file's lock, removing data races when files are created or deleted concurrently. `Location.NewFile` for an existing file also reads its contents under the file's lock, and gives the new `File` its own copy, so it no longer races with `File.Close`.

## [[v7.32.8](https://github.com/C2FO/vfs/releases/tag/v7.32.8)] - 2026-10-27
### Fixed
- CI: `golangci-lint` and the Docker-based integration workflow now run only for the modules a pull request affects (previously all 8 and all 4 integration modules every time), using the same selection as the Go test matrix. The `golangci-lint (required)` and `testcontainers conformance` checks still always report, so required-check rulesets are unaffected.
- CI: The Go test workflow no longer runs on pushes to `main`, since tests already pass on the pull request before merge. Manual runs (`workflow_dispatch`) still test every module.

## [[v7.32.7](https://github.com/C2FO/vfs/releases/tag/v7.32.7)] - 2026-10-27
### Documentation
- `AGENTS.md`: Documented how pull requests select the modules the Go test matrix runs against.

## [[v7.32.6](https://github.com/C2FO/vfs/releases/tag/v7.32.6)] - 2026-10-27
### Fixed
- CI: pull requests now run the Go test matrix only for affected modules (a change confined to `contrib/backend/sqlfs` no longer tests every other module). Changes to CI/lint config, or pushes to `main`, still test every module.

## [[v7.32.5](https://github.com/C2FO/vfs/releases/tag/v7.32.5)] - 2026-10-26
### Documentation
- The API pages in `docs/` are now generated from the Go doc comments with gomarkdoc (`make docs`), and a new `Docs` workflow (`make docs-check`) fails PRs whose docs are out of date. This adds 100+ previously missing symbols (such as `WithClient`, `WithOptions`, `GetClient`, `Location.Authority`, `File.Touch`, and the `gs` retry wrappers), and adds pages for the core interfaces (`docs/vfs.md`), `utils/authority`, and `options/newfile`.
- `s3`: The package documentation is attached to the package again, so the full usage, authentication, and role-assumption docs appear on pkg.go.dev.
- `azure`: The authentication docs now list the environment variables the backend actually reads (`VFS_AZURE_STORAGE_ACCESS_KEY`, `VFS_AZURE_SERVICE_URL`) and the order in which credentials are chosen.
- Fixed examples in the package docs that did not compile or used removed APIs (`backend`, `os`, `gs`, `azure`, `ftp`, `sftp`, `options`), and removed outdated install instructions and the "no third-party backends" note from the core package docs.
- `README.md`: Added the Google Drive backend and `testcontainers`, linked the new docs pages, removed the retired Go Report Card badge, and fixed typos.
- `contrib/backend/README.md` and `docs/conformance_tests.md`: Corrected the IO conformance case count (19), the example `go.mod`, mockery setup, S3 test defaults, and the per-backend environment variables; noted that SQL FS registers explicitly and that an empty `VFS_INTEGRATION_LOCATIONS` runs nothing.
- `testcontainers/README.md`: Corrected when the integration workflow runs and noted that it also runs the contrib container tests.
- `AGENTS.md`: Documented the generated API docs (`make docs`, the `Docs` workflow, and adding a core backend's page) and the `--no-verify` workaround for committing from a git worktree.

## [[v7.32.4](https://github.com/C2FO/vfs/releases/tag/v7.32.4)] - 2026-10-26
### Documentation
- Updated `AGENTS.md` to match the current repository: Go 1.26/1.27 version policy with patch-level guidance, all workflows and modules (testcontainers, gdrive, onedrive, sqlfs), releasegen-driven releases, per-module CHANGELOGs with the `Documentation`/`Performance` types, mockery v3 config, `-race`, and required check gates. Added guidance on open source hygiene (no internal references or AI attribution), integration testing, functional-option dependency injection, Windows pitfalls, `go get -u` raising the `go` directive, and PR/review-comment handling.

## [[v7.32.3](https://github.com/C2FO/vfs/releases/tag/v7.32.3)] - 2026-10-26
### Fixed
- OS backend: `Read`, `Seek` and copying from a file no longer open it read/write (`O_RDWR|O_CREATE`), and `Close` opens an existing file read-only when replacing it, so files the process cannot write to can now be read, and (where their directory is writable) replaced ([#76](https://github.com/C2FO/vfs/issues/76)). Writes still stage to a temp file and rename over the original on `Close`.

## [[v7.32.2](https://github.com/C2FO/vfs/releases/tag/v7.32.2)] - 2026-10-26
### Documentation
- Updated `contrib/backend/README.md` and `testcontainers/README.md` to recommend a stateful in-process fake for conformance testing of SaaS/HTTP-API backends (WireMock or recorded stubs for stateless error paths), based on the new Dropbox fake ([#349](https://github.com/C2FO/vfs/issues/349)).

## [[v7.32.1](https://github.com/C2FO/vfs/releases/tag/v7.32.1)] - 2026-10-26
### Fixed
- `gs`: Impersonated token refresh no longer fails with `context canceled` when the context passed to `GetClient` is canceled after the client is built.

## [[v7.32.0](https://github.com/C2FO/vfs/releases/tag/v7.32.0)] - 2026-10-24
### Added
- Initial commit of the SQL FS community-contributed backend (`sqlfs://`, module `contrib/backend/sqlfs`), storing files as chunked, immutable revisions in PostgreSQL or SQLite through `database/sql`. The backend imports no database driver, does not register itself (construct a `FileSystem` and call `backend.Register`), publishes writes atomically on `Close`, pins readers to a revision, detects concurrent replacement with `ErrConflict`, and performs same-instance copy and move inside the database. Schema creation (`EnsureSchema`) and garbage collection (`Cleanup`) are explicit. Includes the shared conformance/IO suites on SQLite and PostgreSQL (`vfsintegration`, testcontainers).

## [[v7.31.0](https://github.com/C2FO/vfs/releases/tag/v7.31.0)] - 2026-10-23
### Added
- `gs`: Added `ImpersonateServiceAccount` (`impersonateServiceAccount`) to `gs.Options`, which builds the client with an impersonated token for that service account, using `CredentialFile` or Application Default Credentials as the base identity. Copies between filesystems with the same impersonated account and base credentials stay server-side.

## [[v7.30.0](https://github.com/C2FO/vfs/releases/tag/v7.30.0)] - 2026-10-21
### Added
- Initial commit of the Google Drive community-contributed backend (`gdrive://`, module `contrib/backend/gdrive`), backed by a small Drive v3 REST client over `net/http` with `golang.org/x/oauth2` authentication (access token, token source, service account, Application Default Credentials, device code). The authority selects a shared drive; an empty authority is My Drive. Because Drive is ID-addressed and permits duplicate names, paths are resolved by walking folders by name, operations on a path that matches more than one item fail with `ErrAmbiguous`, and file operations refuse folders. A permanent delete in a shared drive that Drive answers with 404 (a content manager cannot delete permanently) falls back to trashing. See `contrib/backend/gdrive/DESIGN.md` for the full set of VFS semantic decisions. Includes unit tests with mockery mocks, the shared conformance/IO suites run against an in-process fake Drive, WireMock testcontainers tests (`vfsintegration`), and credentialed real-drive tests.

### Fixed
- `gdrive`: POST requests are not retried on 429, 503, or a rate-limit 403. A resumable upload stops when a 308 makes no progress and fails when the final chunk has no file resource. Transport errors redact the upload session ID. A folder that shares its name with a file is ambiguous, and a missing child of a cached folder no longer flushes the folder cache.

## [[v7.29.2](https://github.com/C2FO/vfs/releases/tag/v7.29.2)] - 2026-10-21
### Fixed
- `testcontainers`: Replaced the `minio` conformance/IO container with Adobe's `adobe/s3mock` (pinned by tag and digest) for the `s3` backend. MinIO's community edition is now source-only and its images are no longer published (`quay.io/minio/minio` and `minio/minio` both refuse anonymous pulls), so the `testcontainers conformance` CI job failed to provision the `s3` container on every run, including the nightly run on `main`. Both the SSE-off and SSE-on `s3` configurations still run the full conformance and IO suites. Dropped the `testcontainers-go/modules/minio` dependency.

### Documentation
- Listed the new OneDrive contrib backend in the README, and pointed the contrib backend guide at its WireMock tests as the example for HTTP-API backends.
- CI: The `Integration (testcontainers)` workflow now also runs the OneDrive contrib module's WireMock tests.

## [[v7.29.1](https://github.com/C2FO/vfs/releases/tag/v7.29.1)] - 2026-09-22
### Fixed
- `os`: `Seek(0, io.SeekStart)` followed by `Write` appended instead of overwriting from the start. The temp file used to buffer writes was left at EOF by the initial copy, and the reposition was skipped when the cursor was zero.
- `s3`/`gs`: `Seek(0, io.SeekStart)` followed by `Write` on an existing object replaced the whole object with only the newly written bytes instead of overwriting from the start, silently discarding the untouched remainder. `initWriters` gated the download-existing-content step on `cursorPos != 0`, so the offset-zero case skipped downloading the existing object entirely. The gate is now based on whether `Seek`/`Read` was called before the first `Write`, matching the `os` backend's fix above ([#365](https://github.com/C2FO/vfs/issues/365)).
- `ftp`: `Seek(0, io.SeekStart)` followed by `Write` on an existing file replaced the whole file with only the newly written bytes instead of overwriting from the start, silently discarding the untouched remainder. FTP writes streamed directly to the server via `STOR`+`REST`, which can't be relied on to preserve a remote tail beyond what's written (observed against a live `vsftpd` server via the `testcontainers` module). Write now buffers to a local temp file seeded with the full existing content whenever `Seek`/`Read` preceded the first `Write`, and uploads the merged result in full on `Close`, mirroring the `os`/`s3`/`gs` fixes above.
- `ftp`: `Delete` did not flush a pending write-after-seek/read merge buffered locally by the fix above. Deleting a file mid-write left the local temp file orphaned on disk, and a subsequent `Close` call would still upload the buffered content, resurrecting the file `Delete` had just removed. `Delete` now closes the file first, flushing and cleaning up any buffered write, mirroring the existing `s3`/`gs` behavior.
- `testcontainers`: Pin the `minio` conformance/IO container image to `quay.io/minio/minio` instead of `minio/minio`. The `minio/minio` repository no longer exists on Docker Hub, so the `testcontainers conformance` CI job failed to provision the `s3` backend container (`pull access denied for minio/minio, repository does not exist`) on every run. `quay.io/minio/minio` publishes the identical pinned tag.

## [[v7.29.0](https://github.com/C2FO/vfs/releases/tag/v7.29.0)] - 2026-08-28
### Security
- `testcontainers`: Updated Go version to 1.26.7 per the Go version policy in AGENTS.md ([#352](https://github.com/C2FO/vfs/issues/352)) and refreshed dependencies via `go get -u -t ./...` + `go mod tidy` (this module uses a local `replace` on the core VFS module, so it isn't pinned to a published core version).

## [[v7.28.0](https://github.com/C2FO/vfs/releases/tag/v7.28.0)] - 2026-08-28
### Added
- CI: Added a `golangci-lint (required)` gate job to `golangci-lint.yml`, mirroring the `Test (required)` gate added for the `go.yml` test matrix. It depends on the entire per-module `golangci-lint` matrix and fails if any module didn't pass. Swapped it in as the required status check on `main` in place of `golangci-lint (.)`, which only covered the root module and didn't gate contrib modules or `testcontainers`.

## [[v7.27.0](https://github.com/C2FO/vfs/releases/tag/v7.27.0)] - 2026-08-28
### Added
- CI: Added a `Test (required)` gate job to `go.yml` that depends on the entire `test` matrix (all modules/Go versions/OSes) and fails if any matrix job didn't succeed. Added it as a required status check on `main` in place of enumerating the matrix's dynamically-named per-job checks, which change whenever a module, Go version, or OS is added/removed and can't reasonably be listed individually in branch protection.

## [[v7.26.0](https://github.com/C2FO/vfs/releases/tag/v7.26.0)] - 2026-08-28

### Fixed
- CI: Reverted `actions/create-github-app-token` from v3.2.0 to v2.2.2 in `releasegen.yml`, then back to v3.2.0. This was tested as a possible cause of the `releasegen` push failure below; it had no effect either way, so the action stays on v3.2.0.
- CI: `Integration (testcontainers)` (`integration.yml`) no longer triggers on `push` to `main`. It's a required status check on pull requests, but since it also ran on every push, `releasegen`'s post-merge CHANGELOG version-bump commit—brand new and necessarily lacking a check result at push time—was rejected by branch protection (`protected branch hook declined`), blocking all automated releases. It still runs on every PR and on the nightly schedule. **This alone did not resolve the release automation deadlock; see the note below.**
- CI: Confirmed the root cause of the `releasegen` `protected branch hook declined` failure: `main`'s branch protection `required_status_checks` has no bypass mechanism for non-admin identities. Repository admins bypass branch protection entirely (`enforce_admins` is disabled), which is why manual PR merges have always worked; the `releasegen-bot` app is only on the pull-request-bypass and push-restriction allowlists, and classic branch protection has no equivalent bypass for required status checks. Since `releasegen` pushes a brand-new commit directly to `main`, it can never satisfy "must have a successful/skipped/neutral status" for any required context, so the push is always rejected—regardless of which workflows are wired to which events.
- CI: Migrated `main`'s classic branch protection to a GitHub Ruleset (`main-protection`) with the same pull-request-review, code-owner-review, and required-status-check rules, plus an explicit bypass actor for the `releasegen-bot` app with `bypass_mode: always`. Unlike classic branch protection, rulesets support bypassing required status checks for a specific non-admin actor, so `releasegen`'s post-merge push to `main` can now succeed without weakening enforcement for any other contributor.

### Security
- Updated Go version references from 1.25 to 1.26.7 in `go.mod`, `.golangci.yml`, and GitHub Actions workflows (`go.yml`, `golangci-lint.yml`, `go-test-coverage.yml`, `codeql.yml`) per the Go version policy in AGENTS.md, now that Go 1.27 has been released ([#352](https://github.com/C2FO/vfs/issues/352)).
- Updated test matrix in `go.yml` to test Go 1.26 and 1.27 (latest-1 and latest minor versions) per VFS compatibility policy.
- Updated GitHub Actions dependencies:
  - `actions/setup-go` from v6.3.0 to v7.0.0
  - `actions/checkout` from v6.0.2 to v7.0.1
  - `golangci/golangci-lint-action` from v9.2.0 to v9.3.0
  - `vladopajic/go-test-coverage` from v2.18.3 to v2.19.0
  - `docker/login-action` from v4.4.0 to v4.6.0
  - `github/codeql-action` from v4.32.6 to v4.37.7
  - `actions/create-github-app-token` from v2.2.2 to v3.2.0
- Updated dependencies via `go get -u -t ./...` + `go mod tidy`, including `testcontainers/go.mod` (which uses a local `replace` on the core module and picked up the new indirect dependency versions).

## [[v7.25.0](https://github.com/C2FO/vfs/releases/tag/v7.25.0)] - 2026-08-27
### Added
- `backend/s3`: Uploads and downloads now use `feature/s3/transfermanager` instead of the deprecated `feature/s3/manager`. The exported `Client` interface is unchanged, so existing custom clients and mocks keep working; the switch happens through the same internal `ListObjectsV2`-based adapter introduced for listing ([#317](https://github.com/C2FO/vfs/issues/317)).

### Fixed
- `backend/s3`: An `UploadPartitionSize` below the 5MB S3 minimum is now rejected up front, matching the local check the deprecated uploader used to perform. Previously an undersized value passed through silently and only surfaced later as a remote `EntityTooSmall` error on all but the last part.
- `backend/s3`: A `Write` failure that occurs after the local temp file has been created (e.g. the `UploadPartitionSize` validation above, a failed `Seek`, or a failed download of existing content before an in-place edit) no longer leaks an open, orphaned temp file. Callers are not expected to call `Close()` after a failed `Write`, so the temp file is now cleaned up as part of handling the failure itself.
- `backend/s3`: `Close()` after a `Seek` followed by a `Write` no longer leaks an open, orphaned temp file if the deferred upload it triggers fails (e.g. the same undersized `UploadPartitionSize` case above). This is the same gap as the `Write`-time fix, just for the path where the upload itself isn't attempted until `Close()`.
- `backend/s3`: Downloads no longer request a checksum (`ChecksumMode: ENABLED`) on every `GetObject`. `feature/s3/transfermanager` enables this by default; the deprecated `feature/s3/manager` never did, and an S3-compatible provider that doesn't recognize the header could otherwise reject the request.

## [[v7.24.0](https://github.com/C2FO/vfs/releases/tag/v7.24.0)] - 2026-08-27
### Added
- `backend/s3`: Listing now uses the `ListObjectsV2` API instead of the older `ListObjects`. Clients supplied via `WithClient` that do not implement `ListObjectsV2` are transparently adapted to the v1 operation, so the exported `Client` interface is unchanged and existing custom clients and mocks keep working. This also prepares the backend for the migration to `feature/s3/transfermanager`, which requires `ListObjectsV2` ([#317](https://github.com/C2FO/vfs/issues/317)).

### Fixed
- `backend/s3`: Paged listings no longer panic when an S3 response omits `IsTruncated`, and resume with a continuation token derived from the last returned key when the response omits a next marker (which S3 does when no delimiter is set).
- `backend/s3`: A paged listing that reports truncation but supplies no continuation token now returns an error instead of reissuing the identical request forever.
- `backend/s3`: Supplying a client that does not implement `s3.Client` (or a nil client) is now reported rather than silently ignored in favor of a default client. This applies to both the `WithClient` option and the deprecated `FileSystem.WithClient` method; since neither can return an error, the failure is reported by the next call to `Client`. Code that previously passed an unusable client and unknowingly ran against a default client will now see an error.
- `backend/s3`: That same deferred error no longer outlives a subsequent `WithOptions` call. Previously, once an unsupported or nil client was reported, the `FileSystem` was permanently unusable even if valid `Options` were supplied afterward to build a client from scratch.
- `backend/s3`: A typed nil client (e.g. `WithClient((*s3.Client)(nil))`) is now reported the same as an untyped nil. Previously the nil check only caught the untyped case, so a typed nil passed the check, and was stored as a usable-looking client that panicked whenever a method was called on it.
- `backend/s3`: Rejecting a client via `WithClient` now clears any client set by an earlier call, rather than leaving it in place. Previously, swapping in a bad client after a good one left the good client active behind the deferred error; if that error was later cleared by an unrelated `WithOptions` call, the old client silently came back instead of a fresh one being built from the new options.
- `backend/s3`: The deferred client error's message named `s3.Client`, which is ambiguous with the AWS SDK's own `s3.Client` type from a different package. It now names the full import path.
- `backend/s3`: A client without native `ListObjectsV2` support that returns `(nil, nil)` from `ListObjects` no longer panics the adapter; the response is treated as an empty page instead.

## [[v7.23.0](https://github.com/C2FO/vfs/releases/tag/v7.23.0)] - 2026-08-19
### Security
- Upgrade `google.golang.org/grpc` to v1.82.1 (fixes GHSA-hrxh-6v49-42gf).

## [[v7.22.0](https://github.com/C2FO/vfs/releases/tag/v7.22.0)] - 2026-07-25
### Added
- `testcontainers`: New Docker-backed integration test module that runs the shared `backend/testsuite` conformance and IO suites against real backend servers (minio for `s3`, exercised with server-side encryption both on and off; azurite for `azure`; fake-gcs-server for `gs`; atmoz/sftp for `sftp`; and vsftpd for `ftp`) spun up automatically via testcontainers-go. Gated behind the `vfsintegration` build tag and a running Docker daemon, and wired into a dedicated `Integration (testcontainers)` CI workflow so backend conformance is validated on every PR without manual setup or credentials. Derived from the community contribution in [#294](https://github.com/C2FO/vfs/pull/294) by [Nathan Baulch](https://github.com/NathanBaulch), reworked and split into [#346](https://github.com/C2FO/vfs/pull/346), [#347](https://github.com/C2FO/vfs/pull/347), and this module.

### Fixed
- `backend/testsuite`: The conformance suite's special-character filename move test now compares `File.Path()` (raw and identical across every backend) instead of `File.URI()`, which is percent-encoded on some backends (e.g. `sftp`, `ftp`) and raw on others. This lets `sftp` and `ftp` pass the same conformance suite as the object-store backends without changing any backend's URI behavior.

## [[v7.21.0](https://github.com/C2FO/vfs/releases/tag/v7.21.0)] - 2026-07-23
### Added
- `backend/testsuite`: `RunIOTests` now accepts optional `ConformanceOptions`, allowing backends to skip IO sequences they cannot support. `SkipFTPSpecificTests` skips the "Write, Seek, Write" (partial write) cases, which FTP cannot perform.

### Fixed
- `backend/testsuite`: `ExecuteSequence` now treats `io.EOF` returned from a fixed-size read as a valid end-of-file condition and continues the sequence, rather than aborting it. Some backends return `io.EOF` alongside the final bytes of a read.

## [[v7.20.7](https://github.com/C2FO/vfs/releases/tag/v7.20.7)] - 2026-07-23
### Fixed
- `backend/azure`: `Read`/`Seek` on a blob that does not exist now return `os.ErrNotExist` instead of silently operating on an empty temp file, matching the behavior of the other backends (e.g. `s3`).
- `backend/azure`: A `Write` that does not first `Seek` no longer re-downloads the existing blob into the temp file before writing, which previously produced a partial write over the downloaded content. Writes now start from an empty temp file and replace the blob, consistent with the other backends.
- `backend/ftp`: `Location.Exists` now returns `true` for the root location (`/`) instead of attempting to list its (nonexistent) parent directory.

## [[v7.20.6](https://github.com/C2FO/vfs/releases/tag/v7.20.6)] - 2026-07-22
### Fixed
- `backend/os`: Added a cross-reference comment on `toNativeOSPath` pointing at the near-duplicate Windows drive-letter conversion logic in `contrib/vfsevents`'s `fsnotify` watcher, which can't import this unexported helper across module boundaries, so the two stay in sync if this logic changes. No behavior change.

## [[v7.20.5](https://github.com/C2FO/vfs/releases/tag/v7.20.5)] - 2026-07-17
### Fixed
- SFTP backend: Fixed a data race in `FileSystem.connTimerStart`'s `time.AfterFunc` callback, which read/wrote `sftpclient`/`sshConn` without holding `timerMutex`, the same mutex used by `connTimerStart`/`connTimerStop`/`Client`. Also fixed `connTimerStart` leaking a timer goroutine on every call (only the most recently created timer was stoppable) and hardened the callback against acting on a stale, already-superseded timer. See [#338](https://github.com/C2FO/vfs/issues/338).
- SFTP backend tests: Raised the default auto-disconnect duration for the test binary (via a new `TestMain`) so background disconnect timers left running by tests that don't explicitly configure `AutoDisconnect` can no longer fire into later, unrelated tests and panic on their now-torn-down mocks.
- FTP backend: Fixed a data race in `openWriteConnection` where the mocked `StorFrom` call's `io.Reader` argument (an `*io.PipeReader`) was formatted via `fmt`'s `%v` by testify's mock argument diffing - which reflects into unexported struct fields - concurrently with the pipe's writer side being used on another goroutine. The reader is now wrapped in a type with a `String()` method so formatting no longer touches the pipe's internals.
- CI: Added `-race` to the Go test workflow across all modules, now that the above races are fixed.
- CI: Fixed the "Set TMPDIR for Windows" step, which used `shell: cmd` with bash-style `` syntax that `cmd.exe` doesn't expand, so it silently never set `TEMP`/`TMP`. The "Run Tests" step then explicitly set `TEMP`/`TMP` to an empty string (falling back from the never-populated `env.TEMP`/`env.TMP`), which broke cgo's toolchain on Windows once `-race` (which requires cgo) was enabled. The step now uses `shell: pwsh` with the correct `:GITHUB_ENV` syntax and ensures `C:\Temp` exists.
- `contrib/vfsevents`: Temporarily skipped `fsnotify` watcher tests on Windows (`TestFSNotifyWatcherTestSuite`, `TestDebouncing`, `TestDebouncingEdgeCases`, `TestEventAnalysis`) that were previously masked by the broken CI `TEMP`/`TMP` setup above. With `TEMP` now pointing at a real `C:\Temp` directory, these tests expose a pre-existing bug where a `file://` URI built from a Windows drive-letter path round-trips into an invalid native path (e.g. `/C:/Temp/...`) before being passed to `fsnotify.Add()`. Tracked in #344.

## [[v7.20.4](https://github.com/C2FO/vfs/releases/tag/v7.20.4)] - 2026-07-16
### Fixed
- SFTP backend: Replaced the hand-rolled `mockClosableClient` test type with mockery-generated mocks.

## [[v7.20.3](https://github.com/C2FO/vfs/releases/tag/v7.20.3)] - 2026-07-15
### Fixed
- FTP backend: Replaced the hand-rolled `fakeDataConn` test type with mockery-generated mocks, and removed the now-unused `github.com/dsoprea/go-utility` test dependency.

## [[v7.20.2](https://github.com/C2FO/vfs/releases/tag/v7.20.2)] - 2026-07-01
### Fixed
- S3 backend: `isSameAuth` now also compares `Region`, so same-credential copies across different regions fall back to client-side `TouchCopyBuffered` instead of a server-side `CopyObject` call that AWS rejects with `PermanentRedirect`.

## [[v7.20.1](https://github.com/C2FO/vfs/releases/tag/v7.20.1)] - 2026-06-22
### Documentation
- Fix badges in README.md

## [[v7.20.0](https://github.com/C2FO/vfs/releases/tag/v7.20.0)] - 2026-06-19
### Added
- Added `releasegen validate` changelog workflow as pr check

## [[v7.19.0](https://github.com/C2FO/vfs/releases/tag/v7.19.0)] - 2026-06-18
### Added
- CI: Added `Release by Changelog` GitHub Actions workflow (`.github/workflows/releasegen.yml`) to automate versioning and release creation from `CHANGELOG.md` files using ReleaseGen.
### Fixed
- Corrected release dates for `v7.17.0` (2026-06-06) and `v7.18.0` (2026-06-09) in this changelog.
- Migrated prenup config to v2
- Ensure latest go is used setup-go
- Use open source releasegen container
### Security
- updated dependencies

## [v7.18.0] - 2026-06-09
### Fixed
- Fixed GCS `CopyToFile` to compare source and target credentials before using native server-side copy; cross-account GCS copies now read with source auth and write with target auth.

## [v7.17.0] - 2026-06-06
### Fixed
- FTP backend: `File.Close()` now always clears `fs.dataconn` even when `dataConn.Close()` returns an error, preventing a zombie connection (W==nil) from causing a nil-pointer panic on the next write retry.
- FTP backend: `getDataConn()` mode-mismatch branch now clears `fs.dataconn` before returning a close error, applying the same zombie-prevention fix.
- FTP backend: `dataConn.Write()` now returns an error instead of panicking when the internal writer `W` is nil (defense-in-depth guard).
### Security
- Updated `github.com/go-jose/go-jose/v4` to `v4.1.4` and `go.opentelemetry.io/otel/sdk` to `v1.43.0` to address Dependabot advisories.

## [v7.16.1] - 2026-03-25
### Security
- Update deps

## [v7.16.0] - 2026-03-25
### Added
- `backend/os.WithTempDir` option to specify a custom directory for intermediate temporary files during OS write operations, providing a reliable way to resolve cross-device rename issues (#122).
### Fixed
- OS backend now selects temporary file locations on the same device/volume as the target file by default, preventing cross-device rename errors (#122).
- Fixed OS backend handling of Windows drive letters in URIs: the drive letter (e.g. `C:`) is now correctly part of the path (`file:///C:/...`) rather than the authority, conforming to RFC 8089.

## [v7.15.0] - 2026-03-06
### Added
- Added AGENTS.md with comprehensive guidelines for AI agents, including development standards, testing requirements, CHANGELOG/PR process, Go version policy, GitHub Actions maintenance, and module management.
- Added `.windsurf/rules/standards.md`, `.cursor/rules`, and `.claude/CLAUDE.md` files to reference AGENTS.md guidelines for AI coding assistants.

### Fixed
- Updated `.golangci.yml` to exclude gosec false positives (G117, G101, G703, G705) for legitimate code patterns.
- Removed unused nolint directive in `backend/ftp/options.go`.
- Added nolint directives with explanations for AWS SDK v2 deprecation warnings in `backend/s3/file.go` (migration to transfermanager tracked separately).

### Security
- Updated Go version references from 1.24 to 1.25 in `.golangci.yml`, GitHub Actions workflows (golangci-lint.yml, codeql.yml, go-test-coverage.yml).
- Updated GitHub Actions dependencies:
  - `actions/setup-go` from v6.2.0 to v6.3.0
  - `github/codeql-action` from v4.32.0 to v4.32.4
- Updated test matrix in go.yml to test Go 1.25 and 1.26 (latest-1 and latest minor versions) per VFS compatibility policy.

## [v7.14.0] - 2026-01-30
### Added
- Updated .mockery.yml with contrib/backend entry
- Generated missing mocks/Options.go.

## [v7.13.0] - 2026-01-26
### Added
- Exported conformance test functions from `backend/testsuite` package for use by any backend implementation. Fixes #311.
- Added `conformance_test.go` to each core backend (s3, gs, azure, os, mem, sftp, ftp) for running conformance tests independently.
- Added `docs/conformance_tests.md` documentation for backend developers.
- Updated `backend/testsuite/doc.go` with comprehensive usage documentation.
### Security
- Updated all dependencies. Limit github.com/google/renameio/v2 to 2.0.1 because 2.0.2 requires go 1.25.
- Fixed codeql security vulnerablity issue in mem backend: Incorrect conversion of a signed 64-bit integer from strconv.ParseInt
  to a lower bit size type int without an upper bound check.
- Updating to use pin SHAs for github actions versions.
### Fixed
- Avoid type assert and type convert where possible. (https://github.com/C2FO/vfs/pull/303)
- Remove unnecessary S3 `mockClient` type. (https://github.com/C2FO/vfs/pull/305)

## [v7.12.0] - 2026-01-24
### Security
- Updated golang.org/x/crypto for security vulnerabilities.

## [v7.11.1] - 2025-12-19
### Fixed
- AWS S3 role based auth can use the same key with different roles

## [v7.11.0] - 2025-12-19
### Added
- AWS S3 role based auth for non-default profiles. Fixes #308.
- Inline test case structs for consistency.
- Use the correct assertion format overload.
- Always use testing `Setenv` with automatic cleanup.
- Makefile target for unit testing all modules.
- Various assertion consistency improvements.
- Use context from `testing.T` introduced in Go 1.24.
- Define more sentinel errors for more ergonomic error checking.
- Use typed expectations consistently for added type safety.
- Remove unnecessary vfssimple `namedS3ClientMock` type.
### Fixed
- Use walrus assignment where possible.
- Use the `any` keyword where possible.

## [v7.10.0] - 2025-10-07
### Security
- Updated dependencies.
- Updated go v1.23 to v1.24.
- Updated gh action versions.
### Fixed
- Fixed Authority tests broken by stricter parsing of IPv6 address by go 1.24.

## [v7.9.0] - 2025-10-07
### Added
- Added ConnectTimeout option (default 30s) to sftp backend configurable via WithOption or WithConnectTimeout.

## [v7.8.3] - 2025-10-02
### Fixed
- Fixes #289. Inverted logic in SFTP connTimerStart causing premature connection closes

## [v7.8.2] - 2025-09-16
### Fixed
- Use Mockery for Azure unit tests.
- Use more appropriate unit test assertion patterns where possible.
- More reliable mock expectation assertions in unit tests.
- Minor whitespace cleanup. 
- General spelling and grammar corrections.
- Enable testifylint in golangci-lint and fix associated issues.
- Enable 9 other various golangci-lint linters and fix associated issues.
- Check `vfsintegration` tests for lint issues.
- Remove unnecessary mockery types and regenerate with the latest version.
- Use the shared `utils.Ptr` func everywhere.
- Fix typed nil pointer bug in sftp backend.  Fixes #287.

## [v7.8.1] - 2025-08-07
### Fixed
- Fixed typed nil pointer bug in sftp backend.  Fixes #274.

## [v7.8.0] - 2025-08-06
### Added
- updated github actions workflows to support multi-modules.

## [v7.7.0] - 2025-08-05
### Added
- Updated changelog.sh to include checks for mono go repo
- Added .prenup.yml
### Fixed
- fix golangci-lint issues (for v3)

## [v7.6.0] - 2025-08-04
### Added
- Updated mockery config to be v3 compatible.

### Fixed
- Fixes #268. Allow memory filesystem file.Seek to seek to larger than size position.

## [v7.5.1] - 2025-07-24
### Fixed
- Update error wrapping functions to check for nil errors. Fixes #266.

## [v7.5.0] - 2025-07-08
### Added
- Add ability to suppress AWS SDK v2 "WARN Response has no supported checksum. Not validating response payload."
### Securtiy
- Updated dependencies and addressed dependabot issue #18 (CVE-2025-22868).

## [v7.4.1] - 2025-05-05
### Security
- Update dependencies to address a Cross-site Scripting vulnerability in golang.org/x/net. See [CVE-2025-12345](https://cve.mitre.org/cgi-bin/cvename.cgi?name=CVE-2025-12345) for details.

## [v7.4.0] - 2025-04-25
### Added
- contrib/lockfile which provides a portable advisory locking mechanism for VFS files that works across different backends.
### Security
- Updated golangci-lint config (v2) and related gh action (v7).

## [v7.3.0] - 2025-04-15
### Added
- Add more error wrapping to public functions. Fixes #176.

### Fixed
- Remove redundant err check. Fixes #252.

### Security
- Update jwt/v5 to v5.2.2.

## [v7.2.0] - 2025-04-11
### Added
- Added Username field to SFTP and FTP Options structs with environment variable support (VFS_SFTP_USERNAME and VFS_FTP_USERNAME). Fixes #242.

## [v7.1.0] - 2025-03-19
### Added
- Add GetClient functions for each backend to allow for direct access to the underlying client.  Fixes #245.
- Added go-test-coverage action and remove codecove action since it hasn't been uploading for a while.

## [v7.0.1] - 2025-03-18
### Fixes
- [#243](https://github.com/C2FO/vfs/issues/243) - gs backend fails with cloud.google.com/go/storage v1.51.0 due to new wrapped errors.

## [v7.0.0] - 2025-03-17
### Added
- Deprecated usage of Volume and ChangeDir.  Added Authority (to replace Volume).  Fixes #235.
- Deprecate Retry() method in FileSystem interface and related types.
- Deprecate vfs.Option type in favor of specific backend options passed by NewFileSystemOption.
- Add NewFileSystemOption to allow for options, clients, etc to be passed to the FileSystem constructor.  Fixes #238.
- New README.md with logo

### Changed
- S3 backend now returns an s3.Client instead of an s3iface.ClientAPI. *Breaking Change*
- S3 backend s3.Option.Retry field is now an aws.Retryer instead of a (aws) request.Retry. *Breaking Change*
- Azure backend now uses the schema `az://` instead of `https://`. *Breaking Change*
- Azure backend authority is now the blob container name, rather than host + container name. See [README.md](README.md#azure-backend). *Breaking Change*
- GS backend removed use of vfs.Retry in favor of gs.Retryer, which is a more specific type and is now on the fs.Filesystem rather than gs.Options.  Now set with functional option gs.WithRetryer. *BreakingChange*

## [v7.0.0-pre5] - 2025-03-17
### Added
- Add NewFileSystemOption to allow for options, clients, etc to be passed to the FileSystem constructor.  Fixes #238.
- Deprecate Retry() method in FileSystem interface and related types.
- Deprecate vfs.Option type in favor of specific backend options passed by NewFileSystemOption.
- Removed gs backend use of vfs.Retry in favor of gs.Retryer, which is a more specific type and is now on the fs.Filesystem rather than gs.Options.

## [v7.0.0-pre4] - 2025-03-12
### Added
- Deprecated usage of Volume and ChangeDir.  Added Authority (to replace Volume).  Fixes #235.

## [v7.0.0-pre3] - 2025-03-09
### Changed
- Azure backend now uses the schema `az://` instead of `https://`. *Breaking Change*
- Azure backend authority is now the blob container name, rather than host + container name. See [README.md](README.md#azure-backend). *Breaking Change*

## [v7.0.0-pre2] - 2025-03-08
### Fixed
- Fixed go.mod and paths to reflect v7

## [v7.0.0-pre1] - 2025-03-07
### Changed
- S3 backend now returns an s3.Client instead of an s3iface.ClientAPI. *Breaking Change*
- S3 backend s3.Option.Retry field is now an aws.Retryer instead of a (aws) request.Retry. *Breaking Change*

### Security
- S3 backend now uses the `aws-sdk-go-v2` library instead of the deprecated `aws-sdk-go`.
- Updated dependencies.

## [v6.26.0] - 2025-02-19
### Added
- Add support for role based authentication in s3 backend.

### Security
- Update dependencies.
- Update go from 1.22 to 1.23 (since 1.24 is out now).

### Documentation
- Update README.md with go version policy.

## [6.25.1] - 2025-01-09
### Fixed
- The intersection of features #208 and #213 was missed (during rebase).

## [6.25.0] - 2025-01-08
### Added
- Added NewFile option for Content-Type.
- Windows support in the os backend.
### Fixed
- Ability to run all unit tests on Windows.
- Deprecated delete.WithDeleteAllVersions in favor of delete.WithAllVersions.
### Security
- Switched to new Azure SDK (from deprecated github.com/Azure/azure-storage-blob-go)
- Updated dependencies

## [6.24.0] - 2024-12-16
### Security
- updated dependencies

## [6.23.0] - 2024-12-06
### Security
- updated dependencies

## [6.22.0] - 2024-11-06
### Fixed
- [#214](https://github.com/C2FO/vfs/issues/214) Fix issue where s3 backend didn't reset `readEOFSeen` flag when resetting the file cursor during Seek operations.
 
## [6.21.0] - 2024-11-04
### Fixed
- Unit Test improvements: report underlying unit tests errors, always run test cases in a sub-test, always use test suite functions, use more specific assert functions where possible.
- General spelling and grammar corrections everywhere.
- Normalize whitespace: Removed trailing whitespace and superfluous new lines.
- Ensure all mocked types are included in mockery configuration and regenerate.

## [6.20.0] - 2024-10-15
### Added
- Add IncludeInsecureCiphers option to FTP backend.  Fixes #204.

## [6.19.0] - 2024-09-13
### Added
- Add ability to set file permissions after writing an SFTP file. Resolves #202.

## [6.18.0] - 2024-09-12
### Added
- Updated mocks to use mockery Expecter.  Resolves #200.

## [6.17.0] - 2024-09-10
### Added
- Added additionally-supported HostKeyAlgorithms for SFTP backend.  Resolves #198.

## [6.16.0] - 2024-08-24
### Security
- Fixes #196 - Update to latest go and dependencies
  - Update .gvmrc to 1.23.0.
  - Update go.mod min version to Go 1.23.
  - Update actions to test only supported Go versions (1.22, 1.23).
  - Updated dependencies.
  - Update golangci-lint.yml for latest golang-ci-lint version.

## [6.15.1] - 2024-06-18
### Added
- Fixed #193 - Correct method signature for EncodeAuthority to not return an error.
- Updated dependencies.

## [6.15.0] - 2024-06-18
### Added
- Fixed #191 - Add a util functions to encode authority strictly following RFC 3986.

## [6.14.3] - 2024-06-11
### Fixed
- Fixed #189 - Update utils authority package to handle proper encoding/decoding of uri with reserved characters.

## [6.14.2] - 2024-05-30
### Fixed
- Fixed #187 - Update to latest jlaffaye/ftp library to fix issue where FTPS connections were failing due to a bug in the library. Also updated dataconn to continue even if it fails to MakeDir.

## [6.14.1] - 2024-05-28
### Fixed
- Fixed #185 - location.Exists was checking if a list entry was a directory but it was only checking the first entry.

## [6.14.0] - 2024-05-15
### Security
- updated dependencies

## [6.13.2] - 2024-05-15
### Fixed
- Fixed #182 - location.Exists was checking the wrong dir for existence.  Now it checks the file's parent dir for the subdir's existence.
- Corrected where file.Close() occurs then file.Location().NewFile("somefile.txt") but was not respecting the connection reset. Now it does.

## [6.13.1] - 2024-04-24
### Fixed
- Fixed #180 - SFTP backend now only opens files for W (instead of RW) except after read/seek. This should fix issues where server permission are write only.

## [6.13.0] - 2024-03-09
### Fixed
- Fixed #177 - SFTP MoveToFile fails if destination file already exists
### Added
- Updated all backends to use error wrapping for Read, Write, Close, Seek. #174
- Update GS backend to comply with new io integration test suite. #172

## [6.12.1] - 2024-02-23
### Fixed
- Fixed #170 - Fix bug where mem backend doesn't remove fs entries when location.DeleteFile is called

## [6.12.0] - 2024-02-23
### Added
- Fixed #167 - Update CopyToFile to defer file close so cursor is reset.
- Fixes #146 - Update S3 backend to comply with new io integration test suite. Update to no longer write to memory.
- Fixes #156 - Update os backend to comply with new io integration test suite
- Fixes #160 - Update mem backend to comply with new io integration test suite
### Security
- Fixes #165 - Update to latest go and dependencies
  - Update .gvmrc to 1.22.0.
  - Update go.mod min version to Go 1.22.
  - Update actions to test only supported Go versions (1.21, 1.22)
  - Updated dependencies (ie, Google Cloud, Azure, AWS sdks)

## [6.11.4] - 2024-03-08
### Fixed
- Fixed #177 - SFTP MoveToFile fails if destination file already exists

## [6.11.3] - 2024-02-02
### Fixed
- Fixed #158 bug. Updated sftp backend to fix issue where some servers return a generic error message when a file is opened for RW on Read().

## [6.11.2] - 2024-01-30
### Fixed
- Fixed #154 bug. Updated sftp backend to overwrite except after read/seek.

## [6.11.1] - 2024-01-22
### Fixed
- Fixed #152 bug where s3 backend failed to read empty files

## [6.11.0] - 2024-01-22
### Added
- Added support for hmac-sha1 and hmac-sha1-96 and removed hmac-ripemd160

## [6.10.0] - 2023-12-28
### Fixed
- fixed #145 - Remove use of local temp file when reading/seeking from s3 files.  This should improve performance by allowing streaming reads from s3 files.
### Added
- fixes #149 - Add overridable default HostKeyAlgorithms, Ciphers, MACs, and KeyExchanges

## [6.9.1] - 2023-11-21
### Fixed
- fixed sftp backend to consider configured ports other than 22

## [6.9.0] - 2023-09-27

### Security
- Update .gvmrc to 1.21.1. Fixes #143.
- Update go.mod min version to Go 1.20.
- Update actions to test only supported Go versions (1.20, 1.21)
- Updated dependencies (ie, Google Cloud, Azure, AWS sdks)

## [6.8.0] - 2023-07-29
### Added
- ftp backend to support connection via FTP, FTPS (implicit TLS), and FTPES (explicit TLS).

## [6.7.0] - 2023-05-13

### Security
- Update go.mod min version to Go 1.18. Fixes #139.
- Update actions to test only supported Go versions (1.19, 1.20)
- Updated dependencies (ie, Google Cloud, Azure, AWS sdks)

## [6.6.0] - 2022-10-25
### Fixed
- fixed #129(cdd4143) Resolve failing golangci-lint - elliotwutingfeng
- fixed #133 Replaced usage of deprecated ioutil functions with os and io equivalents.

### Security
- Update go.mod min version to Go 1.18. Fixes #131.
- Update actions to test only supported Go versions (1.18, 1.19)
- Updated dependencies (ie, Google Cloud, Azure, AWS sdks)

## [6.5.2] - 2022-07-08
### Fixed
- fixed edge cases where in-memory files either weren't found when they should be, or didn't reset state on new writes

### Fixed
- Replaced pre-generated ssh keypair in sftp options tests with auto-generated pair to remediate false-positive security alerts for hard-coded credentials.

## [6.5.1] - 2022-07-08

### Fixed
- Fixed the azure deleteAllVersions to fetch versions using file path instead of location path

## [6.5.0] - 2022-07-08

### Added
- Add DeleteAllVersions option support for Azure to remove all versions of a file

### Fixed
- Fixed golangci-lint issues
- Fixed #90 - integration were tests failing on move for mem-to-mem move and bad mutex unlock call when doing mem to non-mem move

## [6.4.0] - 2022-06-27

### Added
- Add DeleteAllVersions option support for S3 to remove all versions of a file
- Add DeleteAllVersions option support for GS to remove all versions of a file

### Security
- Update dependencies
- Update .gvmrc

## [6.3.0] - 2022-05-16
### Security
- Update go.mod min version to Go 1.17
- Update actions/setup-go action to v3
- Update actions/checkout action to v3
- Update golangci/golangci-lint-action action to v3
- Update actions to test only supported Go versions (1.17, 1.18)
- Updated dependencies (ie, Google Cloud, Azure, AWS sdks)

## [6.2.0] - 2022-04-28
### Added
- Add S3 option ForcePathStyle.  Fixes #96
- Add S3 option DisableServerSideEncryption. Fixes #98

## [6.1.0] - 2022-02-18
### Added
- Added utils.PathToURI() func to change path to OS URI.  resolves #112

## [6.0.2] - 2021-12-03
### Fixed
- fixed linting issues with missing godoc on exported functions and new build tag formatting.
- fixed #92 (broken by #72) where calling ListByPrefix() was fail from non-root locations when calling file-level prefixes.
- fixed azure helper func for vfssimple, ensuring it works on File URIs in addition to Location URIs
- fixed #97 by updating vfssimple logic to ensure the most specific registered backend that matches a url is used, not just the first one it comes across.  Updated vfssimple docs.
- Added vfssimple tests.  Zero to 100% coverage.
- Fix codecov validation which got lost when converting to github actions.  Removed .travis.yml.

## [6.0.1] - 2021-11-07
### Fixed
- fixed #103 Ensures that sftp backend closed underlying SSH connection on autodisconnect, not just SFTP subsystem.

## [6.0.0] - 2021-09-29
### Changed
- Modified sftp Key Exchange option to accept an array instead of a string, allowing multiple kex algorithms

### Upgrade steps

With v6.0.0, sftp.Options struct changed to accept an array of Key Exchange algorithms rather than a string. To update, change the syntax of the auth commands.
```
"keyExchanges":"diffie-hellman-group-a256"
```
becomes
```
"keyExchanges":["diffie-hellman-group-a256"]
```

## [5.10.0] - 2021-09-16
### Changed
- Modified S3 file.go so that on the initial read when the remote file is downloaded, a temporary file is locally created
using concurrent go routines to download parts of the file vs. a single request to download the whole object
### Fixed
- Fixed #100 Rolled back Seek validation before Copy or Move in SFTP backend due to bug on some SFTP servers and how we cache open "file handles"

## [5.9.0] - 2021-09-07
### Added
- Add support (and tests) for Go 1.17. Updated dependencies.
- Updated golangci.yml config.
### Fixed
- fixed broken backend integration test.

## [5.8.0] - 2021-08-24
### Fixed
- fixed #82 Return error when CopyTo/MoveTo functions are called when Seek offset is not (0,0) for all backends,
not just GCS.
- fixed #84 where sftp connections were never disconnected in a long-lived app.  Added Close to sftp backend Client interface.  Close client automatically 10 seconds (configurable in Options) after connecting unless reset by calling some server request action.
### Deprecated
- Deprecating utils.TouchCopy (#89).
### Added
- Added utils.TouchCopyBuffered(#89). TouchCopyBuffered uses a min buffer size of 256MB and allows for a
  custom buffer size to be set with filesystem options. Improves large file transfer with negligible impact on smaller file transfers.

## [5.7.0] - 2021-07-23
### Added
- Add support of keyexchanges algorithm as a sftp option

## [5.6.0] - 2021-07-19
### Fixed
- fixed #71 Listing a Google Cloud Storage bucket does not return things in the root of the bucket
- fixed #78 Return error when CopyTo/MoveTo functions are called when Seek offset is not (0,0) for GS
### Performance
- fixed #74 utils.TouchCopy() unnecessarily calls file.Size()

## [5.5.7] - 2021-05-12
### Fixed
- fixed: do not offset number of bytes read for memfs (#70) Jeffrey Larson <jeffothy@gmail.com>
- fixed S3 VFS backend throws an error when you open then close a file.  shivanigaurh-c2fo
- fixed minor markdown doc formatting of type headers
### Added
- Add Azure Blob Storage backend. Dusty McIlvain <dustin.mcilvain@c2fo.com>
- Add github actions for testing and linting (golangci-lint)

## [5.5.6] - 2021-02-07
### Fixed
- fixed failing test due to CI asking for mod tidy.
- fixed ineffectual assignment failures keeping vfs from achieving 100% in goreportcard.
- fixed #48 bug where 'invalid cross-device link' error occurs when renaming os files that are found on different devices/volumes including temp dirs.
- fixed #53 bug where s3 file tests were failing due to a deferred removal of a temp file.

### Security
- Upgraded dependencies.  Required regen of S3 API mock due to a couple new methods.
  SSH returns a different error  text since Go 1.14 (only affects 1 test).

## [5.5.5] - 2020-12-11
### Fixed
- fixes #49 - Update sftp.Options struct tags

## [5.5.4] - 2020-07-06
### Fixed
- fixes #21 - OS file.Location().ChangeDir(something/) should not affect location
- fixes #44 - make S3 waitUntilFileExists Exists error more descriptive of root error
- fixes #45 - fix ASCII diagram alignment for SFTP doc
### Added
- Improved test coverage for os.FileSystem

## [5.5.3] - 2020-05-11
### Fixed
- Addresses an issue where writes/touch calls on the vfs.File backend did not work properly on AWS-hosted SFTP environments. (See https://github.com/pkg/sftp/pull/310/files)

## [5.5.2] - 2020-04-23
### Fixed
- Ensure that writing truncates existing file. Fixes #40

## [5.5.1] - 2020-02-20
### Fixed
- Ensure that spaces (url encoded or not) in filenames and paths work as expected when copying (particularly for s3 to s3 native copyObject). Fixes #36.

## [5.5.0] - 2019-09-09
### Added
- SFTP backend vfs implementation

## [5.4.0] - 2019-08-24
### Added
- Added fallback to TouchCopy for S3/GCS implementations for CopyTo and MoveTo operations between files and locations which use different authentication and region configurations. When possible, the directory copy/move operations will be used by the underlying clients.

## [5.3.0] - 2019-08-24
### Added
- ACL can now be passed in as an s3.Option value. See
https://docs.aws.amazon.com/AmazonS3/latest/dev/acl-overview.html#canned-acl for values.

## [5.2.3] - 2019-08-07
### Fixed
- The GS implementation of location.List() returned an empty string for files found inside a persistent "folder" object
created in the UI or by creating a zero-length object ending with "/".  These objects are now ignored.
- Fixed a gs-to-gs copy bug that became visible with integration tests added in v5.2.2.

## [5.2.2] - 2019-07-17
### Fixed
- The OS implementation of file.MoveToLocation() now ensures that the target directory exists before attempting to move the file

## [5.2.1] - 2019-07-17
### Fixed
- Missing error check in utils.UpdateLastModifiedByMoving()
- Minor goreportcard checks failed. Now 100%

## [5.2.0] - 2019-07-16
### Added
- In-Memory backend vfs implementation
- Included the in-memory backend to the list of registered backends used in backend_integration_test
- Checking for existence at the start of various File functions (size, seek, etc) and returning and error if the file does not exist on the OS backend
- Tests in  backend_integration_test that ensure that operations done on non-existent files throw an error
- mem.md in vfs/docs, updated link to it in the README.md
### Fixed
- Relative path validation in utils.go now disallows empty names
### Changed
- utils_test.go now expects an empty string NOT to validate
- updated README to include "Touch()" definition under the File interface rather than the Location interface
- updated README to exclude "in-memory-backend" from the list of ideas

## [5.1.0] - 2019-07-08
### Added
- Added Touch() method to File interface and implemented in each backend.
- Increased test coverage in both os and s3 backends.

## [5.0.0] - 2019-06-18
### Changed
- Defined stricter definitions in interfaces, largely related to input requirements being more
URI compliant.
- FileSystem's NewFile and NewLocation required absolute paths.  Locations NewFile and NewLocation require relative paths.
- Added/Updated several new utils functions for URI validation across implementations.
- Ensure native methods are being used for atomic functions like copy or move/rename where possible
- Document expected behavior with empty readers in all copy and move function as well as io.Copy
- ListByPrefix now allows relative paths.
### Added
- Integration test suite for backend developers that ensures expected interface behaviors and tests interactions
between implementations.
- Examples of io.Copy usage in docs.
### Fixed
- Fixed [#10](https://github.com/C2FO/vfs/issues/10)
- Fixed vfssimple bug that would return os file system if the uri had the word 'file' anywhere in it even if was s3, like s3://bucket/path/to/file.txt
- Fixed bug where MoveToLocation was returning the old file with updated location rather
than a brand new file with new location.  Since File may represent a non-existent file, the original file should still be valid.

## [4.0.0] - 2019-05-22

### Release Notes

1. Added the Retry() method to the FileSystem interface, along with a no-op default retryer.
2. Integrated the newly defined retryer interface into the GCS implementation of VFS and now allow the retry method to be injected as a FileSystem option.
3. Integrated the request.Retryer from the s3 client as an injectable implementation for the S3 vfs.Option.

### Upgrade steps

With v4.0.0, we introduced the ability to add a 'retry' option to each registered file system. This version bump will require an update to any existing FileSystem implementations. If a custom retryer is not required by the implemented file system, the default retryer can be returned.

```
func (fs *FileSystem) Retry() vfs.Retry {
	return vfs.DefaultRetryer()
}
```

## [3.0.0] - 2019-04-22

Initial release for go modules compliant project.

## [2.1.4] - 2019-04-05
### Fixed
- Remove go modules from v2 since we don't prefix path with `/v2`.
  See github.com/c2fo/vfs/issues/14.
