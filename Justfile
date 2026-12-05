set default-list
set shell := ["bash", "-euo", "pipefail", "-c"]

pig_commit := "68250b35c0038eae49a7a381f29d5ff5beb5a87c"
pig_source := absolute_path(".pig/src")
pig := absolute_path(".pig/bin/pig")
modules := `ls -d extensions/*/ frontend/ 2>/dev/null | tr '\n' ' '`
out := "dist/pig-crush"

export PIG_SOURCE_ROOT := pig_source

build: pig schemes
    mkdir -p dist
    rm -f {{ out }}
    {{ pig }} piglet build piglet.yaml --format binary --targets linux/amd64 --out {{ out }}

pig:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "$(git -C {{ pig_source }} rev-parse HEAD 2>/dev/null)" != "{{ pig_commit }}" ]; then
        rm -rf {{ pig_source }}
        git clone --quiet --filter=blob:none --no-checkout https://github.com/MichaelKinsy/PiG {{ pig_source }}
        git -C {{ pig_source }} checkout --quiet {{ pig_commit }}
    fi
    if [ ! -x {{ pig }} ] || [ {{ pig_source }}/.git/HEAD -nt {{ pig }} ]; then
        go -C {{ pig_source }} build -trimpath -o {{ pig }} ./cmd/pig
    fi

run: build
    ./{{ out }}

schemes:
    #!/usr/bin/env bash
    set -euo pipefail
    schemes=extensions/crush-base24/schemes
    if [ ! -d "$schemes/base24" ]; then
        git submodule update --init --depth 1 "$schemes"
    fi
    git -C "$schemes" sparse-checkout set base24

schemes-update:
    git submodule update --init --remote --depth 1 extensions/crush-base24/schemes
    git -C extensions/crush-base24/schemes sparse-checkout set base24

[group('Go')]
check: pig schemes lint test
    test -z "$(gofmt -l {{ modules }})"
    uvx --with mdformat-gfm mdformat --wrap 120 --check $(git ls-files --cached --others --exclude-standard '*.md')
    {{ pig }} piglet validate piglet.yaml

[group('Go')]
fmt:
    gofmt -w {{ modules }}
    uvx --with mdformat-gfm mdformat --wrap 120 $(git ls-files --cached --others --exclude-standard '*.md')

[group('Go')]
lint: schemes
    for module in {{ modules }}; do (cd "$module" && GOWORK=off golangci-lint run --config {{ absolute_path(".golangci.yml") }} ./...); done

[group('Go')]
tidy:
    for module in {{ modules }}; do (cd "$module" && GOWORK=off go mod tidy); done

[group('Test')]
test: schemes
    #!/usr/bin/env bash
    set -euo pipefail
    export PIG_CRUSH_THEMES="$(mktemp -d)"
    trap 'rm -rf "$PIG_CRUSH_THEMES"' EXIT
    (cd extensions/crush-base24 && GOWORK=off go test -run TestExportThemes .)
    for module in {{ modules }}; do (cd "$module" && GOWORK=off go test -race ./...); done

[group('Test')]
test-e2e: build
    PIG_CRUSH_BINARY={{ absolute_path(out) }} node --test --test-timeout=240000 tests/*.test.mjs
