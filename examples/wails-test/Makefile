BINARY   ?= hestia-wails-test
OUTPUT   ?= build/$(BINARY)

.PHONY: all build debug frontend clean run dev bindings

all: build

bindings:
	wails3 generate bindings -ts -names

frontend: bindings
	cd frontend && bun install && bun run build

build: frontend
	wails3 build -o $(OUTPUT)

debug: frontend
	wails3 build -tags webkit2_41 -o $(OUTPUT)

dev:
	wails3 dev -config ./build/config.yml -port 9240

clean:
	rm -rf frontend/node_modules frontend/dist build

run: build
	./$(OUTPUT)
