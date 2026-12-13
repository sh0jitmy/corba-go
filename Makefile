include includes/common.mk

GO_FILES       ?= $(shell find . -name '*.go')

default: all $(DEFAULT_GOALS)
tools: dev-tools


.PHONY: all build clean idlc generate services run-naming run-event install fuzz test-coverage e2e e2e-omniorb interop

IDLC_BIN = bin/idlc
NAMING_BIN = bin/naming-service
EVENT_BIN = bin/event-service

all: build

build: idlc services

idlc:
	@echo "Building IDL compiler..."
	@mkdir -p bin
	go build -o $(IDLC_BIN) cmd/idlc/main.go

generate: idlc
	@echo "Generating Go code from IDL..."
	@cd services/naming && ../../$(IDLC_BIN) -pkg naming CosNaming.idl
	@cd services/event && ../../$(IDLC_BIN) -pkg event CosEvent.idl
	@./$(IDLC_BIN) -pkg interopgen -out interop/omniorb/gen interop/omniorb/interop.idl

services:
	@echo "Building CORBA services..."
	@mkdir -p bin
	go build -o $(NAMING_BIN) cmd/naming-service/main.go
	go build -o $(EVENT_BIN) cmd/event-service/main.go

clean:
	@echo "Cleaning binaries and generated code..."
	rm -rf bin/
	rm -f services/naming/*_types.go services/naming/*_stub.go services/naming/*_skel.go
	rm -f services/event/*_types.go services/event/*_stub.go services/event/*_skel.go

run-naming:
	@echo "Starting Naming Service..."
	go run cmd/naming-service/main.go

run-event:
	@echo "Starting Event Service..."
	go run cmd/event-service/main.go

test-coverage:
	@echo "Running tests with coverage..."
	$(GO) test -race -coverprofile=coverage.out -covermode=atomic ./...
	$(GO) tool cover -func=coverage.out

fuzz:
	@echo "Running fuzz smoke tests..."
	$(GO) test -fuzz=FuzzCDRDecoder -fuzztime=3s ./orb/cdr
	$(GO) test -fuzz=FuzzGIOPDecode -fuzztime=3s ./orb/giop
	$(GO) test -fuzz=FuzzParseIOR -fuzztime=3s ./orb/iop
	$(GO) test -fuzz=FuzzParseIDL -fuzztime=3s ./idlc

e2e:
	@echo "Running NamingService & EventService E2E tests..."
	$(GO) test -race -v ./e2e/...

e2e-omniorb:
	@echo "Running omniORB Docker E2E test..."
	$(GO) test -tags=omniorb_e2e -v ./e2e/...

interop: idlc
	@echo "Building Linux interop binaries and running omniORB Docker suite..."
	mkdir -p bin/interop
	CGO_ENABLED=0 GOOS=linux GOARCH=$$(go env GOARCH) go build -o bin/interop/go_server ./interop/omniorb/go_server
	CGO_ENABLED=0 GOOS=linux GOARCH=$$(go env GOARCH) go build -o bin/interop/go_client ./interop/omniorb/go_client
	CGO_ENABLED=0 GOOS=linux GOARCH=$$(go env GOARCH) go build -o bin/interop/naming-service ./cmd/naming-service
	CGO_ENABLED=0 GOOS=linux GOARCH=$$(go env GOARCH) go build -o bin/interop/event-service ./cmd/event-service
	docker build -f interop/omniorb/Dockerfile -t corba-go-omniorb-interop .
	docker run --rm corba-go-omniorb-interop

install: build
	@echo "Installing binaries to $${GOPATH:-$$HOME/go}/bin..."
	@mkdir -p $${GOPATH:-$$HOME/go}/bin
	cp $(IDLC_BIN) $${GOPATH:-$$HOME/go}/bin/
	cp $(NAMING_BIN) $${GOPATH:-$$HOME/go}/bin/
	cp $(EVENT_BIN) $${GOPATH:-$$HOME/go}/bin/
	@echo "Install complete!"
