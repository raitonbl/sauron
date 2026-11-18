# Runs the built hecate binary against the feature files here. HECATE_BINARY names the
# binary; by default the one `make -C ../cli build` produces.
HECATE_BINARY ?= $(abspath ../cli/bin/hecate)

.PHONY: test

test:
	HECATE_BINARY=$(HECATE_BINARY) go test -count=1 ./...
