.PHONY: all build run clean setup

BINARY = frameforge

ifeq ($(OS),Windows_NT)
    BINARY := $(BINARY).exe
endif

all: build

setup:
	@bash scripts/setup.sh

build:
	@bash -c '. scripts/setup.sh && echo "Building FrameForge..." && go build -o $(BINARY) . && echo "Build complete: $(BINARY)"'

run:
	@bash -c '. scripts/setup.sh && go build -o $(BINARY) . && echo "Starting FrameForge..." && ./$(BINARY)'

clean:
	@rm -f frameforge frameforge.exe
	@echo "Cleaned."
