# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
### Removed
- **BREAKING CHANGE**: Removed the deprecated `Location.Volume` and `Location.ChangeDir` methods, which are no longer part of `vfs.Location`. Use `Authority().String()` and `NewLocation()` instead ([#236](https://github.com/C2FO/vfs/issues/236), [#260](https://github.com/C2FO/vfs/pull/260)).

### Changed
- **BREAKING CHANGE**: The module now requires `github.com/c2fo/vfs/v8`. Update imports from `github.com/c2fo/vfs/v7`.

### Fixed
- Synced the `v8` branch with `main` through v7.42.1.

## [[contrib/backend/onedrive/v0.3.2](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.3.2)] - 2027-01-01
### Fixed
- Moving a file onto itself no longer deletes it when the file had been read first, when it had not been uploaded yet, or when the target is opened through another `FileSystem` for the same drive. The move succeeds and leaves the file as it is. A move that only changes the letter case of the path no longer falls back to copying and deleting, which could also delete the file ([#454](https://github.com/C2FO/vfs/issues/454)).
- Moving a missing file onto itself returns an error that matches `fs.ErrNotExist` ([#454](https://github.com/C2FO/vfs/issues/454)).

## [[contrib/backend/onedrive/v0.3.1](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.3.1)] - 2027-01-01
### Documentation
- Noted in the README that shortcuts to shared folders are not supported ([#400](https://github.com/C2FO/vfs/issues/400)).

## [[contrib/backend/onedrive/v0.3.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.3.0)] - 2026-11-05
### Added
- Native listing: `Location` implements `vfs.EntryLister`, so `list.Entries` reads each folder once, following Graph's paging, and reports every file's size and modification time from the listing instead of requesting them file by file. A location that does not exist, or lies below a file, lists nothing. A 401 ends a listing after being reported once, and a folder Graph refuses access to matches `fs.ErrPermission`.

## [[contrib/backend/onedrive/v0.2.3](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.2.3)] - 2026-11-03
### Fixed
- Updated core VFS dependency to v7.33.1, which adds the `list.Entries` listing API.

## [[contrib/backend/onedrive/v0.2.2](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.2.2)] - 2026-11-02
### Fixed
- Copy request headers with `maps.Copy` ([#391](https://github.com/C2FO/vfs/issues/391)).

## [[contrib/backend/onedrive/v0.2.1](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.2.1)] - 2026-10-26
### Documentation
- Fixed README examples, added `vfssimple` usage, and documented the credential fallback order, tenant defaults, and test environment variables.

## [[contrib/backend/onedrive/v0.2.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.2.0)] - 2026-10-26
### Security
- Updated indirect test dependencies `github.com/klauspost/compress` to v1.18.7, `github.com/moby/go-archive` to v0.3.0, and `github.com/moby/sys/user` to v0.4.1 to resolve Dependabot advisories.

## [[contrib/backend/onedrive/v0.1.0](https://github.com/C2FO/vfs/releases/tag/contrib%2Fbackend%2Fonedrive%2Fv0.1.0)] - 2026-10-21
### Fixed
- A failed upload on `Close` keeps the written content so `Close` can be retried; `Delete` discards it.
- The upload-session chunk that reaches the end of the file must return the committed file, otherwise the file is looked up and `Close` fails unless it has the full size. A `WithChunkSize` above Graph's 60 MiB limit fails before the upload starts.
- A concurrently created folder name that turns out to be a file is no longer used as a parent folder.
- Authentication options are last-one-wins: applying device code or interactive browser after client credentials (or the reverse) no longer keeps the earlier credentials.
- Client credentials without `WithUserDrive`, `WithSiteDrive`, or `WithDriveID` fail with an error naming those options instead of a Graph `/me/drive` error.
- Copy and move onto an existing file fall back to a streamed overwrite when Graph reports `nameAlreadyExists`, as personal accounts do because they ignore `conflictBehavior=replace`.
- Access tokens are cached until five minutes before expiry, so credentials that spawn a process per token (Azure CLI) are not invoked on every request.

### Added
- Initial commit of the OneDrive community-contributed backend (`onedrive://`), backed by a small Microsoft Graph REST client over `net/http` with `azidentity` authentication (access token, client credentials, device code, interactive browser, default credential) and user, site, or drive selection.
- `WithBaseURL` and `WithHTTPClient` options for pointing the backend at proxies or a test server.
- Unit tests using mockery mocks of `types.Client`/`types.UploadSession`, WireMock testcontainers tests of the Graph protocol (`vfsintegration` tag), and a credentialed conformance test against a real drive.
