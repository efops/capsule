PREFIX ?= /usr/local
BIN    := bin/capsule

.PHONY: build linux cipher cipher-linux install test clean

build: ## build for this machine
	CGO_ENABLED=0 go build -o $(BIN) .

linux: ## build static Linux binaries for arm64 and amd64
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/capsule-linux-arm64 .
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/capsule-linux-amd64 .

cipher: ## build capsule-cipher, the cipher in Rust, for this machine (needs cargo); go test then checks it against the Go code
	cargo build --release --manifest-path cipher/Cargo.toml

cipher-linux: ## build static capsule-cipher binaries for Linux; needs rustup targets {x86_64,aarch64}-unknown-linux-musl
	RUSTFLAGS="-C linker=rust-lld" cargo build --release --manifest-path cipher/Cargo.toml --target x86_64-unknown-linux-musl --target aarch64-unknown-linux-musl
	mkdir -p bin
	cp cipher/target/x86_64-unknown-linux-musl/release/capsule-cipher bin/capsule-cipher-linux-amd64
	cp cipher/target/aarch64-unknown-linux-musl/release/capsule-cipher bin/capsule-cipher-linux-arm64

install: ## install $(BIN) on this Linux host; run as root. For a cross-built binary: make install BIN=bin/capsule-linux-amd64
	sh dist/install.sh $(BIN)

test: ## unit tests, then every suite against the installed binary; needs Linux, root, busybox-static, nftables, python3, and this user in the capsule group
	go test .
	sudo sh test/smoke.sh $(PREFIX)/bin/capsule
	CAPSULE_HELPER=off sh test/smoke.sh $(PREFIX)/bin/capsule
	sudo sh test/mesh.sh $(PREFIX)/bin/capsule
	CAPSULE_HELPER=off sh test/mesh.sh $(PREFIX)/bin/capsule
	sg capsule -c "sh test/mesh.sh $(PREFIX)/bin/capsule"
	cd test/sock && CGO_ENABLED=0 go build -o ../../bin/sock .
	sudo sh test/cell.sh $(PREFIX)/bin/capsule bin/sock
	CAPSULE_HELPER=off sh test/cell.sh $(PREFIX)/bin/capsule bin/sock
	sg capsule -c "sh test/cell.sh $(PREFIX)/bin/capsule bin/sock"
	sudo sh test/order.sh $(PREFIX)/bin/capsule
	sh test/order.sh $(PREFIX)/bin/capsule
	sg capsule -c "sh test/helper.sh $(PREFIX)/bin/capsule"
	sudo sh test/tissue.sh $(PREFIX)/bin/capsule
	sh test/tissue.sh $(PREFIX)/bin/capsule
	sudo sh test/takeover.sh $(PREFIX)/bin/capsule
	sh test/takeover.sh $(PREFIX)/bin/capsule
	sudo sh test/placement.sh $(PREFIX)/bin/capsule
	sh test/placement.sh $(PREFIX)/bin/capsule
	sudo sh test/data.sh $(PREFIX)/bin/capsule
	sh test/data.sh $(PREFIX)/bin/capsule
	sudo sh test/idle.sh $(PREFIX)/bin/capsule
	sh test/idle.sh $(PREFIX)/bin/capsule
	sudo sh test/agent.sh $(PREFIX)/bin/capsule
	sh test/agent.sh $(PREFIX)/bin/capsule
	sudo sh test/mcp.sh $(PREFIX)/bin/capsule
	sh test/mcp.sh $(PREFIX)/bin/capsule
	sudo sh test/offline.sh $(PREFIX)/bin/capsule
	sudo sh test/telemetry.sh $(PREFIX)/bin/capsule
	sh test/telemetry.sh $(PREFIX)/bin/capsule
	sudo sh test/dashboard.sh $(PREFIX)/bin/capsule
	sh test/dashboard.sh $(PREFIX)/bin/capsule
	sudo sh test/levels.sh $(PREFIX)/bin/capsule
	sh test/levels.sh $(PREFIX)/bin/capsule
	sudo sh test/outer.sh $(PREFIX)/bin/capsule
	sh test/outer.sh $(PREFIX)/bin/capsule
	sudo sh test/guard.sh $(PREFIX)/bin/capsule
	sg capsule -c "sh test/guard.sh $(PREFIX)/bin/capsule"
	sudo sh test/latency.sh $(PREFIX)/bin/capsule
	sg capsule -c "sh test/latency.sh $(PREFIX)/bin/capsule"
	sudo sh test/e2e.sh $(PREFIX)/bin/capsule
	sudo sh test/scale.sh $(PREFIX)/bin/capsule
	sudo sh test/guide.sh $(PREFIX)/bin/capsule

clean:
	rm -rf bin
