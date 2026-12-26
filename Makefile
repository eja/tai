BIN_DIR := bin
BINARY  := $(BIN_DIR)/tai
CMD     := ./cmd/tai

.PHONY: build run clean tidy

build:
	mkdir -p $(BIN_DIR)
	go build -o $(BINARY) $(CMD)

clean:
	rm -rf $(BIN_DIR)
