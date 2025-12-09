# Binary name
BINARY_NAME=synq

# Build the application
build:
	@echo "Building..."
	go build -o bin/$(BINARY_NAME) ./cmd/synq

# Run tests
test:
	@echo "Running tests..."
	go test ./... -v

# Clean build artifacts
clean:
	@echo "Cleaning..."
	go clean
	rm -rf bin/

# Run the application (example)
run: build
	@./bin/$(BINARY_NAME)

# Start local databases
up:
	docker compose up -d

# Stop local databases
down:
	docker compose down
