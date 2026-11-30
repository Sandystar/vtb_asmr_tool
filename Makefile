APP_NAME := vtb_asmr_tool
VERSION := $(shell grep 'const Version =' internal/version/version.go | sed -E 's/.*"([^"]+)".*/\1/')

.PHONY: frontend build-desktop build-server docker clean

frontend:
	cd frontend && npm install && npm run build

build-desktop: frontend
	mkdir -p dist/$(APP_NAME)-$(VERSION)
	go build -trimpath -tags desktop,production -ldflags="-s -w" -o dist/$(APP_NAME)-$(VERSION)/$(APP_NAME) ./cmd/desktop
	cp -r data.sample dist/$(APP_NAME)-$(VERSION)/data

build-server: frontend
	mkdir -p dist
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -tags server -o dist/$(APP_NAME)-server ./cmd/server

docker:
	docker build -t $(APP_NAME):$(VERSION) -t $(APP_NAME):latest .

clean:
	rm -rf dist build/bin frontend/dist
