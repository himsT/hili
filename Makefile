BINARY := bin/hili

.PHONY: build run migrate test fmt vet web-install web-dev web-build check clean

build:
	mkdir -p bin
	go build -trimpath -o $(BINARY) ./cmd/hili

run:
	go run ./cmd/hili

migrate:
	go run ./cmd/hili migrate

test:
	go test ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './web/*')

vet:
	go vet ./...

web-install:
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

check: fmt vet test web-build

clean:
	rm -rf bin web/dist
