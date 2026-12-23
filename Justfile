set minimum-version := '1.59.0'

set lazy

set default-list
set default-script

set shell := ['bash', '-euo', 'pipefail', '-c']
set script-interpreter := ['bash', '-euo', 'pipefail']

# The patched PiG that `pig piglet build` compiles
export PIG_SOURCE_ROOT := justfile_directory() / '.pig/source'

# Without PIG_HOME, a released PiG keeps its build cache in ~/.pig
pig := 'env PIG_HOME=' + quote(env('PIG_HOME', cache_directory() / 'piglin-build')) + ' ' + require('pig')
out := justfile_directory() / 'dist/piglin'
manifest := justfile_directory() / 'dist/staged/piglets/piglin/piglet.yaml'
golangci_config := justfile_directory() / '.golangci.yml'
modules := `ls -d components/*/extensions/*/ components/pig-kit/ piglets/*/frontend/ | tr '\n' ' '`
markdown := `git ls-files --cached --others --exclude-standard '*.md' | while read -r file; do [ -e "$file" ] && echo "$file"; done | tr '\n' ' '`

# Copy each Piglet and the shared components into dist/staged, where PiG can build it
[group('build')]
stage:
    node scripts/stage-piglets.mjs

# Write PiG's source with the patches of patches/ into .pig/source
[group('build')]
patch:
    node scripts/pig-source.mjs apply

# Build the Binary into dist/piglin
[group('build')]
build: stage patch
    mkdir -p dist
    rm -f {{ quote(out) }}
    {{ pig }} piglet build {{ quote(manifest) }} --format binary --targets linux/amd64 --out {{ quote(out) }}

# Build the Binary and start it
[group('build')]
run: build
    {{ quote(out) }}

# Run the CI checks: lint, tests, vulnerability scan, go.mod tidiness, config and Markdown format, manifest validation
[group('verify')]
check: lint test test-scripts vuln validate
    for dir in {{ modules }}; do
        (cd "$dir" && GOWORK=off go mod tidy -diff)
    done
    dprint check
    uvx --with mdformat-gfm --with mdformat-frontmatter mdformat --wrap 120 --check {{ markdown }}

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

# Run the tests of the repository's scripts
[group('verify')]
test-scripts:
    node --test scripts/*.test.mjs

# Build the Binary and run the end-to-end tests in tmux
[group('verify')]
test-e2e: build
    PIGLIN_BINARY={{ quote(out) }} node --test --test-timeout=240000 piglets/piglin/tests/*.test.mjs

# Scan the dependencies of the given module directories for known vulnerabilities, default all
[group('verify')]
vuln *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && GOWORK=off go run golang.org/x/vuln/cmd/govulncheck@latest ./...)
    done

# Validate the staged manifests
[group('verify')]
validate: stage
    {{ pig }} piglet validate {{ quote(manifest) }}

# Write the commits of .pig/source back to patches/
[group('maintain')]
export-patches:
    node scripts/pig-source.mjs export

# Rewrite Go, YAML, TOML, JSON and Markdown files to the project format
[group('maintain')]
fmt *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && golangci-lint fmt --config {{ quote(golangci_config) }})
    done
    dprint fmt
    uvx --with mdformat-gfm --with mdformat-frontmatter mdformat --wrap 120 {{ markdown }}

# Run go mod tidy on the given module directories, default all
[group('maintain')]
tidy *dirs=modules:
    for dir in {{ dirs }}; do
        (cd "$dir" && GOWORK=off go mod tidy)
    done
