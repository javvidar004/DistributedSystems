FROM golang:1.26.6-alpine3.24

WORKDIR /app

ENV GOPROXY=https://proxy.golang.org,direct

# Install dependencies
COPY go.mod .
COPY go.sum .
RUN set -eux; \
	for i in 1 2 3; do \
		go mod download && exit 0; \
		echo "go mod download failed (attempt ${i}), retrying..."; \
		sleep 3; \
	done; \
	echo "Falling back to direct module download"; \
	GOPROXY=direct go mod download

COPY . .


CMD [ "go", "run", "main.go" ]