set shell := ["zsh", "-cu"]

default:
  just --list

fmt:
  gofmt -w cmd internal

test:
  go test ./...

build:
  go build -o ./bin/dump ./cmd/dump

run *args:
  go run ./cmd/dump {{args}}

export-codex out="./out":
  out="{{out}}"; out="${out#out=}"; go run ./cmd/dump --agent codex --out "$out"

export-claude out="./out":
  out="{{out}}"; out="${out#out=}"; go run ./cmd/dump --agent claude --out "$out"

export-gemini out="./out":
  out="{{out}}"; out="${out#out=}"; go run ./cmd/dump --agent gemini --out "$out"

export-opencode out="./out":
  out="{{out}}"; out="${out#out=}"; go run ./cmd/dump --agent opencode --out "$out"

export-all out="./out" since="" limit="50":
  out="{{out}}"; since="{{since}}"; limit="{{limit}}"; out="${out#out=}"; since="${since#since=}"; limit="${limit#limit=}"; if [[ "$since" == limit=* && "$limit" == "50" ]]; then limit="${since#limit=}"; since=""; fi; if [[ -n "$since" ]]; then go run ./cmd/dump --agent codex --agent claude --agent gemini --agent opencode --out "$out" --since "$since" --limit "$limit"; else go run ./cmd/dump --agent codex --agent claude --agent gemini --agent opencode --out "$out" --limit "$limit"; fi

clean:
  rm -rf ./bin ./out
