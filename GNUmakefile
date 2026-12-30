HOSTNAME=registry.terraform.io
NAMESPACE=thoughtwave
NAME=thoughtwave
VERSION=0.1.0
OS=$(shell go env GOOS)
ARCH=$(shell go env GOARCH)
BINARY=terraform-provider-${NAME}
# Absolute path, not "~" -- Terraform's provider_installation block does NOT
# tilde-expand paths written into .terraformrc, so a literal "~" there fails
# with "no such file or directory" even though the shell commands below
# (mkdir/cp) happily expand it themselves. Caught by an actual end-to-end
# `terraform apply` test, not just a build/vet pass.
INSTALL_DIR=$(HOME)/.terraform.d/plugins/${HOSTNAME}/${NAMESPACE}/${NAME}/${VERSION}/${OS}_${ARCH}

# Path to write the local dev override .terraformrc
# Override with: make dev-override TFRC=/path/to/.terraformrc
TFRC ?= $(HOME)/.terraformrc

default: build

build:
	go build -o ${BINARY} .

# install copies the binary into the local plugin cache so `terraform init` can find it
# without hitting the registry. Useful for day-to-day development.
install: build
	mkdir -p ${INSTALL_DIR}
	cp ${BINARY} ${INSTALL_DIR}/

# dev-override writes a .terraformrc provider_installation override that redirects
# registry.terraform.io/thoughtwave/thoughtwave to the locally built binary.
# Run once per machine; then just `make build` and `terraform apply` picks up the new binary.
# Usage:
#   make dev-override              # writes to ~/.terraformrc
#   make dev-override TFRC=/path   # writes to a custom path
dev-override: build
	mkdir -p ${INSTALL_DIR}
	cp ${BINARY} ${INSTALL_DIR}/
	@echo 'provider_installation {' > ${TFRC}
	@echo '  dev_overrides {' >> ${TFRC}
	@echo '    "${HOSTNAME}/${NAMESPACE}/${NAME}" = "${INSTALL_DIR}"' >> ${TFRC}
	@echo '  }' >> ${TFRC}
	@echo '  direct {}' >> ${TFRC}
	@echo '}' >> ${TFRC}
	@echo "Wrote dev override to ${TFRC} -- point your example directories at:"
	@echo "  source = \"${HOSTNAME}/${NAMESPACE}/${NAME}\""

clean:
	rm -f ${BINARY}

fmt:
	gofmt -w ./...

vet:
	go vet ./...

test:
	go test ./... -v -timeout 120s

.PHONY: build install dev-override clean fmt vet test
