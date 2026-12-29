# Deploy to a server.
# systemd, compose-binary or compose-image: a directory in devops/deploy.
DEPLOY_MODE     ?= systemd

.PHONY: deploy

deploy: ## Deploy to a server; DEPLOY_MODE is a directory in devops/deploy
	./devops/deploy/$(DEPLOY_MODE)/deploy.sh deploy
