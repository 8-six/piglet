set minimum-version := '1.59.0'

set lazy

set default-list
set default-script

set shell := ['bash', '-euo', 'pipefail', '-c']
set script-interpreter := ['bash', '-euo', 'pipefail']

pig := require('pig')
out := justfile_directory() / 'dist/pig-crush'
golangci_config := justfile_directory() / '.golangci.yml'
modules := `ls -d components/*/extensions/*/ components/crush-shared/ frontend/ | tr '\n' ' '`
markdown := `git ls-files --cached --others --exclude-standard '*.md' | while read -r file; do [ -e "$file" ] && echo "$file"; done | tr '\n' ' '`

# Build the Binary into dist/pig-crush
[group('build')]
build:
    mkdir -p dist
    rm -f {{ quote(out) }}
    {{ pig }} piglet build piglet.yaml --format binary --targets linux/amd64 --out {{ quote(out) }}

# Build the Binary and start it
[group('build')]
run: build
    {{ quote(out) }}

# Run the CI checks: lint, tests, vulnerability scan, go.mod tidiness, config and Markdown format, manifest validation
[group('verify')]
check: lint test vuln validate
    for dir in {{ modules }}; do
        (cd "$dir" && GOWORK=off go mod tidy -diff)
    done
    dprint check
    uvx --with mdformat-gfm mdformat --wrap 120 --check {{ markdown }}

# Check formatting and run the linters on the given module directories, default all
[group('verify')]
lint *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && golangci-lint fmt --config {{ quote(golangci_config) }} --diff)
        (cd "$dir" && GOWORK=off golangci-lint run --config {{ quote(golangci_config) }} ./...)
    done

# Run the Go unit tests with the race detector on the given module directories, default all
[group('verify')]
test *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && GOWORK=off go test -race -shuffle=on ./...)
    done

# Run the Go performance benchmark and report allocations
[group('verify')]
bench:
    (cd components/crush-base24/extensions/crush-base24 && GOWORK=off go test -run '^$' -bench . -benchmem ./...)

# Build the Binary and run the end-to-end tests in tmux
[group('verify')]
test-e2e: build
    PIG_CRUSH_BINARY={{ quote(out) }} node --test --test-timeout=240000 test/*.test.mjs

# Scan the dependencies of the given module directories for known vulnerabilities, default all
[group('verify')]
vuln *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && GOWORK=off go run golang.org/x/vuln/cmd/govulncheck@latest ./...)
    done

# Validate piglet.yaml
[group('verify')]
validate:
    {{ pig }} piglet validate piglet.yaml

# Rewrite Go, YAML, TOML, JSON and Markdown files to the project format
[group('maintain')]
fmt *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && golangci-lint fmt --config {{ quote(golangci_config) }})
    done
    dprint fmt
    uvx --with mdformat-gfm mdformat --wrap 120 {{ markdown }}

# Run go mod tidy on the given module directories, default all
[group('maintain')]
tidy *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && GOWORK=off go mod tidy)
    done
