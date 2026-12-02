REGISTRY   ?= pocket
IMAGE_NAME ?= pocket
TAG        ?= latest
IMAGE      := $(REGISTRY)/$(IMAGE_NAME):$(TAG)

.PHONY: build push run test test-backend test-frontend test-unit test-e2e

build:
	docker build -t $(IMAGE) .

push: build
	docker push $(IMAGE)

run:
	docker run --rm -p 8000:8000 --env-file backend/.env $(IMAGE)

test: test-backend test-frontend

test-backend:
	$(MAKE) -C backend test

test-frontend:
	$(MAKE) -C frontend test

test-unit:
	$(MAKE) -C frontend test-unit

test-e2e:
	$(MAKE) -C frontend test-e2e
