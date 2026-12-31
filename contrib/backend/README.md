# Community Backends

This directory contains community-contributed VFS backends that are not officially supported as part of the core VFS library.

## Available Backends

| Backend | Scheme | Description |
|---------|--------|-------------|
| [Dropbox](./dropbox/README.md) | `dbx://` | Dropbox cloud storage |
| [OneDrive](./onedrive/README.md) | `onedrive://` | Microsoft OneDrive and SharePoint document libraries via the Graph API |
| [Google Drive](./gdrive/README.md) | `gdrive://` | Google Drive (My Drive and shared drives) via the Drive v3 API |
| [SQL FS](./sqlfs/README.md) | `sqlfs://` | Files stored in PostgreSQL or SQLite through `database/sql`. Not auto-registered: build a `FileSystem` and call `backend.Register(sqlfs.Scheme, fsys)` |

## Using a Community Backend

Community backends are **not** automatically registered. You must explicitly import them:

```go
import (
    "github.com/c2fo/vfs/v8/vfssimple"
    _ "github.com/c2fo/vfs/contrib/backend/dropbox/v2"  // registers dbx:// scheme
    _ "github.com/c2fo/vfs/contrib/backend/gdrive"   // registers gdrive:// scheme
    _ "github.com/c2fo/vfs/contrib/backend/onedrive" // registers onedrive:// scheme
)

func main() {
    // Now dbx://, gdrive:// and onedrive:// URIs work with vfssimple
    file, err := vfssimple.NewFile("dbx:///path/to/file.txt")
    // ...
}
```

SQL FS is the exception: it does not register itself on import. Build a `FileSystem` with your `*sql.DB` and call
`backend.Register(sqlfs.Scheme, fsys)`; see its [README](./sqlfs/README.md).

Each contrib backend is its own Go module, so `go get` the ones you use, for example
`go get github.com/c2fo/vfs/contrib/backend/onedrive`. The OneDrive backend needs credentials, such as
`VFS_ONEDRIVE_ACCESS_TOKEN`, in the environment to be used through `vfssimple`; see its
[README](./onedrive/README.md).

## Contributing a New Backend

Want to contribute a backend? Follow these guidelines:

### 1. Structure

Create a new directory under `contrib/backend/`:

```
contrib/backend/yourbackend/
├── go.mod                 # Separate module (see versioning below)
├── go.sum
├── README.md              # Documentation for your backend
├── doc.go                 # Package documentation
├── fileSystem.go          # vfs.FileSystem implementation
├── fileSystem_test.go     # Unit tests
├── location.go            # vfs.Location implementation
├── location_test.go
├── file.go                # vfs.File implementation
├── file_test.go
├── options.go             # Configuration options
├── conformance_test.go    # Integration tests (see Testing Requirements)
└── mocks/                 # Generated mocks for testing
    └── Client.go
```

### 2. Versioning

Each contrib backend has its own `go.mod` for independent versioning:

```go
module github.com/c2fo/vfs/contrib/backend/yourbackend

go 1.26.7  // same go directive as core VFS

require (
    github.com/c2fo/vfs/v8 v8.0.0  // a published core VFS version
    // ... your backend's dependencies
)
```

This allows:
- Independent release cycles
- Isolated dependencies (your backend's deps don't affect core VFS)
- Clear compatibility requirements

### 3. Interface Implementation

Implement the core VFS interfaces:

- **`vfs.FileSystem`** - Factory for locations and files
- **`vfs.Location`** - Directory/path operations
- **`vfs.File`** - File operations (implements `io.Reader`, `io.Writer`, `io.Seeker`, `io.Closer`)

Register your backend in `init()`:

```go
func init() {
    backend.Register(Scheme, NewFileSystem())
}
```

### 4. Testing Requirements

#### Unit Tests
- Use `testify.Suite` with mocked dependencies
- Use **Mockery** (v3) for generating mocks: add a `.mockery.yaml` to your module (see `gdrive/`, `onedrive/`, or `sqlfs/`); Dropbox's mocks are configured in the repository root `.mockery.yaml`

#### Integration Tests (Conformance Tests)

The `backend/testsuite` package provides conformance tests that verify your backend correctly implements the VFS interfaces. **This is critical for ensuring consistent behavior across all backends.**

See the full documentation: [docs/conformance_tests.md](../../docs/conformance_tests.md)

**What's tested:**
- `RunConformanceTests` — FileSystem, Location, and File interface compliance
- `RunIOTests` — the Read/Write/Seek sequences in `DefaultIOTestCases()` (19 cases)

**Example conformance test:**

```go
//go:build vfsintegration

package yourbackend

import (
    "os"
    "testing"
    "github.com/c2fo/vfs/v8/backend/testsuite"
)

func TestConformance(t *testing.T) {
    token := os.Getenv("YOUR_TOKEN")
    if token == "" {
        t.Skip("YOUR_TOKEN not set, skipping integration tests")
    }

    fs := NewFileSystem(WithAccessToken(token))
    location, err := fs.NewLocation("", "/vfs-test/")
    if err != nil {
        t.Fatalf("failed to create location: %v", err)
    }

    // Configure options for backend-specific limitations
    opts := testsuite.ConformanceOptions{
        SkipTouchTimestampTest: true,  // if backend has timestamp limitations
        SkipFTPSpecificTests:   false,
    }

    testsuite.RunConformanceTests(t, location, opts)
}

func TestIOConformance(t *testing.T) {
    token := os.Getenv("YOUR_TOKEN")
    if token == "" {
        t.Skip("YOUR_TOKEN not set, skipping integration tests")
    }

    fs := NewFileSystem(WithAccessToken(token))
    location, _ := fs.NewLocation("", "/vfs-test/")
    testsuite.RunIOTests(t, location)
}
```

**Run with:**
```bash
YOUR_TOKEN=xxx go test -v -tags=vfsintegration ./... -run TestConformance
```

**ConformanceOptions:**
| Option | When to Use |
|--------|-------------|
| `SkipTouchTimestampTest` | Backend doesn't update `LastModified` on identical content |
| `SkipFTPSpecificTests` | Backend has FTP-like IO limitations |

#### Automated (container-based) conformance without credentials

The same conformance suites can run automatically — no tokens or
pre-provisioned accounts — when there is something local to test against. See
the [`testcontainers/` module README](../../testcontainers/README.md#adding-a-backend)
for the pattern:

- **Backends with a containerizable server** (object stores, SFTP/FTP, etc.):
  point the backend at a container and delegate to `backend/testsuite`.
- **SaaS / HTTP-API backends with no emulator** (e.g. Dropbox and Google
  Drive; OneDrive currently has WireMock tests only): write a small **stateful in-process fake** of the REST API (an
  `httptest.Server`) and run the conformance suites against it on every
  `go test` — no credentials, Docker, or build tag. The conformance suites are
  inherently stateful (upload, list, move, read back, delete), which a
  request-matching stub such as WireMock cannot express without brittle scenario
  state machines. The backend needs a way to be aimed at the fake (a custom
  endpoint/base-URL option, or an injectable client such as `WithClient`). See
  [`dropbox/fakeServer_test.go`](dropbox/fakeServer_test.go) and
  [`gdrive/fakedrive_test.go`](gdrive/fakedrive_test.go) for worked examples.
  Use a [WireMock](https://wiremock.org/) container or plain recorded stubs for
  **stateless error-path fidelity** instead (`404`, `429` + `Retry-After`,
  expired tokens, 5xx retries); see
  [`onedrive/wiremock_test.go`](onedrive/wiremock_test.go) and
  [`gdrive/wiremock_test.go`](gdrive/wiremock_test.go).

Keep these tests **in your contrib module** (importing `testcontainers-go` and
`backend/testsuite`) so the extra dependencies stay isolated from core VFS and
from the core `testcontainers/` harness.

### 5. Documentation

Your README should include:
- Installation instructions
- Authentication/configuration
- Usage examples
- API limitations and workarounds
- Performance considerations

### 6. Code Style

Follow the existing patterns in core backends and other contrib packages:
- Functional options for configuration (`WithOptionName()`)
- Wrapped errors with context
- Comprehensive error handling

## Support Level

Community backends are maintained by the community and may not receive the same level of support as core backends. Issues and PRs are welcome, but response times may vary.

If a community backend gains significant adoption and a maintainer willing to provide ongoing support, it may be considered for promotion to a core backend.
