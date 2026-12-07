set default-list
set shell := ["bash", "-euo", "pipefail", "-c"]

pig_commit := "0494c0c9bae9951eaf8ab745a42450352a9b8e79"
pig_source := absolute_path(".pig/src")
pig := absolute_path(".pig/bin/pig")
modules := `ls -d extensions/*/ frontend/ 2>/dev/null | tr '\n' ' '`
out := "dist/pig-crush"

export PIG_SOURCE_ROOT := pig_source

build: pig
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

[group('Go')]
check: pig lint test
    test -z "$(gofmt -l {{ modules }})"
    uvx --with mdformat-gfm mdformat --wrap 120 --check $(git ls-files --cached --others --exclude-standard '*.md' | while read -r markdown; do [ -e "$markdown" ] && echo "$markdown"; done)
    {{ pig }} piglet validate piglet.yaml

[group('Go')]
fmt:
    gofmt -w {{ modules }}
    uvx --with mdformat-gfm mdformat --wrap 120 $(git ls-files --cached --others --exclude-standard '*.md' | while read -r markdown; do [ -e "$markdown" ] && echo "$markdown"; done)

[group('Go')]
lint:
    for module in {{ modules }}; do (cd "$module" && GOWORK=off golangci-lint run --config {{ absolute_path(".golangci.yml") }} ./...); done

[group('Go')]
tidy:
    for module in {{ modules }}; do (cd "$module" && GOWORK=off go mod tidy); done

[group('Test')]
test:
    #!/usr/bin/env bash
    set -euo pipefail
    export PIG_CRUSH_THEMES="$(mktemp -d)"
    trap 'rm -rf "$PIG_CRUSH_THEMES"' EXIT
    (cd extensions/crush-base24 && GOWORK=off go test -run TestExportThemes .)
    for module in {{ modules }}; do (cd "$module" && GOWORK=off go test -race ./...); done

[group('Test')]
test-e2e: build
    PIG_CRUSH_BINARY={{ absolute_path(out) }} node --test --test-timeout=240000 test/*.test.mjs
