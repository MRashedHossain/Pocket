REGISTRY   ?= pocket
IMAGE_NAME ?= pocket-frontend
TAG        ?= latest
# CI sets this to --with-deps to also install Chromium's system libraries (needs sudo).
PLAYWRIGHT_INSTALL_FLAGS ?=
IMAGE      := $(REGISTRY)/$(IMAGE_NAME):$(TAG)

.PHONY: build push run install lint test test-unit test-e2e

build:
	docker build -t $(IMAGE) .

push: build
	docker push $(IMAGE)

run:
	docker run --rm -p 5173:5173 $(IMAGE)

install:
	npm ci

lint:
	npm run lint

test: lint test-unit test-e2e

test-unit:
	npm test

test-e2e:
	npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium
	npm run test:e2e
