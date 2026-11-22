# Runs the built sauron binary against the feature files here. SAURON_BINARY names the
# binary; by default the one `make -C ../cli build` produces.
SAURON_BINARY ?= $(abspath ../cli/bin/sauron)

.PHONY: test

test:
	SAURON_BINARY=$(SAURON_BINARY) go test -count=1 ./...
