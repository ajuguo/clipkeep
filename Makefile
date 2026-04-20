APP_NAME := clipkeeper
DIST_DIR := dist

.PHONY: build build-windows-amd64 test clean

build: build-windows-amd64

build-windows-amd64:
	./scripts/build.sh windows-amd64 "$(DIST_DIR)/windows-amd64/$(APP_NAME).exe"

test:
	go test ./...

clean:
	rm -rf $(DIST_DIR)
