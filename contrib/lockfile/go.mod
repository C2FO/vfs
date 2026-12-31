module github.com/c2fo/vfs/contrib/lockfile/v2

go 1.26.7

require (
	github.com/c2fo/vfs/v8 v8.0.0
	github.com/stretchr/testify v1.12.1
)

require go.yaml.in/yaml/v3 v3.0.5 // indirect

replace github.com/c2fo/vfs/v8 => ../..
