module github.com/zer0touch/mcp-pita

go 1.26.0

require (
	github.com/BurntSushi/toml v1.6.0
	github.com/creack/pty v1.1.24
	github.com/surrealdb/surrealdb.c.go v0.1.0
	go.mitchellh.com/libghostty v0.0.0-20261210001628-889c7843ea1c
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/surrealdb/surrealdb.c.go/driver/go => github.com/surrealdb/surrealdb.c.go/driver/go v0.0.0-20260306101610-bada31230021
