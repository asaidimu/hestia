BINARY   ?= hestia-music-player
OUTPUT   ?= build/$(BINARY)

.PHONY: all build debug frontend clean run dev bindings

# mattn/go-sqlite3 only compiles the FTS5 module with the sqlite_fts5 tag.
# Full-text indexes (IndexTypeFullText) and TextSearch queries fail at runtime
# without it ("no such module: fts5"), so every sqlite-consuming Go command
# below carries it. Binaries that don't import
# core/persistence/sqlite are unaffected by the tag.
GOTAGS ?= sqlite_fts5

all: build

bindings:
	wails3 generate bindings -ts -names

frontend: bindings
	cd frontend && bun install && bun run build

build: frontend
	wails3 build -tags "$(GOTAGS)"

debug: frontend
	wails3 build -tags "$(GOTAGS)"

dev:
	wails3 dev -config ./build/config.yml -port 9240

clean:
	rm -rf frontend/node_modules frontend/dist build

run: build
	./$(OUTPUT)
