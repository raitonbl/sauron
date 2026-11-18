# Delegates only: `make <component>/<target>` runs <target> in <component>/Makefile, e.g.
# make cli/build, make cli/test, make cli/lint, make integration-test/test.

.PHONY: FORCE

cli/%: FORCE
	$(MAKE) -C cli $*

integration-test/%: FORCE
	$(MAKE) -C integration-test $*

FORCE:
