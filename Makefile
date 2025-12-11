# Binary name
BINARY_NAME=synq

# Build the application
build:
	@echo "Building..."
	go build -o bin/$(BINARY_NAME) ./cmd/synq

# Run unit tests
test-unit:
	@echo "Running unit tests..."
	go test ./... -v

# Run integration tests
test-integration:
	@echo "Running integration tests..."
	go test ./tests -v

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
