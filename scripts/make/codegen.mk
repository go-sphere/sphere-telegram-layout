# The part of code generation that all layouts share. gen/proto, gen/docs, gen/all
# and clean are in the Makefile, because they depend on what the project has.
.PHONY: gen/wire gen/conf gen/deps codegen-check codegen-baseline codegen-verify

gen/wire: ## Generate dependency injection code with Silk
	cd cmd/app/ && $(SILK_CLI) gen

gen/conf: ## Generate example config; write config.json only if missing
	$(INTERNAL_TOOLS) ./cmd/tools/config gen --output config_gen.json
	@if [ ! -f config.json ]; then cp config_gen.json config.json; fi

# Refresh the buf dependencies in buf.lock. Run it deliberately and commit the
# result: generation, `init` included, uses the committed lock as is.
gen/deps: ## Refresh buf dependencies
	$(BUF_CLI) dep update
	$(BUF_CLI) dep prune

# Generated api/** is gitignored; codegen.sha256 is its tracked digest baseline.
codegen-check: ## Compare generated api/** with the codegen.sha256 baseline
	./scripts/codegen-digest.sh check

codegen-baseline: ## Record generated api/** digests in codegen.sha256
	./scripts/codegen-digest.sh update

codegen-verify: ## Regenerate api/** with pinned plugins; check idempotency and baseline
	./scripts/verify-codegen.sh
