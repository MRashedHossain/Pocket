REGISTRY   ?= pocket
IMAGE_NAME ?= pocket-backend
TAG        ?= latest
IMAGE      := $(REGISTRY)/$(IMAGE_NAME):$(TAG)

.PHONY: build push run test vet vapid

build:
	docker build -t $(IMAGE) .

push: build
	docker push $(IMAGE)

run:
	go run cmd/server/main.go

vet:
	go vet ./...

# Integration tests need Postgres: uses DATABASE_URL_TEST when set, otherwise
# starts a throwaway postgres:16 container for the duration of the run.
test: vet
	./scripts/with-test-db.sh go test -count=1 ./...

# Print a new VAPID key pair for Web Push (add to .env, with VAPID_SUBJECT).
vapid:
	@go run ./cmd/vapid
