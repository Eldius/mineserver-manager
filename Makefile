
# Personal/local workflows only.
# CI-style checks (test, lint, vulncheck, validate) and releases live in
# taskfile.yaml — run them via `go tool task <name>`.

TEST_SERVER ?= 192.168.0.185

api:
	OPENOBSERVE_AUTH_TOKEN=$(OPENOBSERVE_AUTH_TOKEN) \
		go run ./cmd/api

test:
	go tool task test

validate:
	go tool task validate

install: snapshot
	$(eval TMP := $(shell mktemp -d))
	@echo "temp folder: $(TMP)"
	go run ./cmd/cli install --dest $(TMP) --headless --rcon-enabled --motd "My Awsome Server" --level-name "My Precious" --seed "$(TMP)"

versions:
	go run ./cmd/cli install --list

put: snapshot
	echo 'rm /home/eldius/.bin/mineserver' | sftp $(USER)@$(TEST_SERVER)
	echo 'put ./dist/mineserver-cli_linux_arm64_v8.0/mineserver .bin/' | sftp $(USER)@$(TEST_SERVER)

install-remote:
	@echo "###################################"
	@echo "#  Backing up old instalation...  #"
	@echo "###################################"
	@echo
	ssh $(USER)@$(TEST_SERVER) '~/.bin/mineserver backup save --instance-folder /mineservers/vanila-1.21.3-aikar --backup-folder /mineservers/backup'
	@echo
	@echo
	@echo "##################################"
	@echo "#  Cleaning old installation...  #"
	@echo "##################################"
	@echo
	ssh $(USER)@$(TEST_SERVER) 'rm -rf /mineservers/vanila-1.21.3-aikar'
	@echo
	@echo
	@echo "###############################"
	@echo "#  Making a clean install...  #"
	@echo "###############################"
	@echo
	ssh $(USER)@$(TEST_SERVER) '~/.bin/mineserver install \
		--version 1.21.3 \
		--motd "A new test server" \
		--level-name "My test world" \
		--rcon-enabled \
		--rcon-passwd "MyStrongP@ss#123" \
		--headless \
		--dest /mineservers/vanila-1.21.3-aikar \
		--seed "5516949179205280665" \
		--memory-limit 2g \
		--whitelist-user Eldius'

backup-remote:
	@echo "###############################"
	@echo "#  Backing up instalation...  #"
	@echo "###############################"
	@echo
	ssh $(USER)@$(TEST_SERVER) '~/.bin/mineserver backup save \
		--instance-folder /mineservers/test-server-backup \
		--backup-folder /mineservers/backup \
		--max-backup-files 5'

restore-remote:
	@echo "###############################"
	@echo "#  Backing up instalation...  #"
	@echo "###############################"
	@echo
	ssh $(USER)@$(TEST_SERVER) '~/.bin/mineserver backup restore \
		--debug \
		--instance-folder /mineservers/test-server-backup-restore \
		--backup-file /mineservers/backup/server-mundo-da-duda_2024-12-06_00-00-01_backup.zip'

.tmp:
	-mkdir -p .tmp

get-remote-backups: .tmp
	sftp $(USER)@$(TEST_SERVER):/mineservers/backup/test-server-backup_*_backup.zip* .tmp/

build-sandbox:
	docker buildx build --tag=eldius/mineserver-api:dev .

sandbox: build-sandbox
	docker run --rm -p 8080:8080 eldius/mineserver-api:dev

.release-tag:
	@echo ""
	@echo "##############################"
	@echo "# Generating next version... #"
	@echo "##############################"
	@echo ""
	@echo "Next version: $(VERSION)"
	@echo ""
	@echo ""

	git tag $(VERSION)
	git push
	git push --tags
	@echo "------------------------------"
	@echo ""

snapshot:
	go tool task snapshot

release: .release-tag
	go tool goreleaser release --clean
