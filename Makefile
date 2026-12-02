# Delegates only: `make <component>/<target>` runs <target> in <component>/Makefile, e.g.
# make cli/build, make cli/test, make cli/lint, make plugin-sdk/test, make integration-test/test,
# make docs/build, make webapp/build.

.PHONY: FORCE

cli/%: FORCE
	$(MAKE) -C cli $*

plugin-sdk/%: FORCE
	$(MAKE) -C plugin-sdk $*

integration-test/%: FORCE
	$(MAKE) -C integration-test $*

docs/%: FORCE
	$(MAKE) -C docs $*

webapp/%: FORCE
	$(MAKE) -C webapp $*

FORCE:
#note
