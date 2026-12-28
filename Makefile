# Setup helpers for running your own renwspy host (docs/deployment.md).
# Targets never overwrite a file that exists: delete it to make a new one.

# openssl runs in the pinned golang image (OpenSSL 3, SHA-1 signing allowed),
# so hosts that refuse SHA-1 (Fedora, RHEL) or lack openssl work the same.
OPENSSL_IMAGE ?= golang:1.27.4
OPENSSL ?= docker run --rm -i --security-opt label=disable -u "$$(id -u):$$(id -g)" \
	-v "$$PWD":/w -w /w $(OPENSSL_IMAGE) sh -c 'umask 077; exec openssl "$$@"' openssl
# The server container's user (Dockerfile); generated files are handed to it.
CONTAINER_UID ?= 10001

SECRETS_DIR ?= secrets
# Your Wii's client certificate and key, PEM, for make nas-cert (docs/services/nas.md).
WII_CERT ?=
WII_KEY ?=

# The directory shares the secrets target's name, so recipes make it rather than a
# rule; an existing directory keeps its mode.
mkdir = { [ -d $(SECRETS_DIR) ] || { mkdir -p $(SECRETS_DIR) && chmod 0711 $(SECRETS_DIR); }; }
# The container user must be able to enter the directory: others' x bit, or ownership.
access = [ -n "$$(find $(SECRETS_DIR) -maxdepth 0 \( -perm -0001 -o -user $(CONTAINER_UID) \))" ] || \
	echo 'The container user (UID $(CONTAINER_UID)) cannot enter $(SECRETS_DIR): chmod 0711 $(SECRETS_DIR)'
# $(call genrsa,bits) and $(token) write $@ through a temporary file, mode 0400.
genrsa = $(mkdir) && cd $(SECRETS_DIR) && $(OPENSSL) genrsa -traditional -out $(@F).tmp $(1) 2>/dev/null \
	&& chmod 0400 $(@F).tmp && mv $(@F).tmp $(@F) && echo 'made $@'
token = $(mkdir) && cd $(SECRETS_DIR) && $(OPENSSL) rand -hex -out $(@F).tmp 32 \
	&& chmod 0400 $(@F).tmp && mv $(@F).tmp $(@F) && echo 'made $@'
owner = if [ "$$(id -u)" = 0 ]; then chown $(CONTAINER_UID):$(CONTAINER_UID) $(1); else \
	echo 'Give the files to the container user (UID $(CONTAINER_UID)):'; \
	echo '  sudo chown $(CONTAINER_UID):$(CONTAINER_UID) $(1)'; fi

SECRETS = preauth_key.pem password_key admin_token ea_link_token web_auth_key.pem web_peer_key.pem

.PHONY: help secrets nas-cert

help:
	@echo 'make secrets        keys and tokens in $(SECRETS_DIR)/ ($(SECRETS))'
	@echo 'make nas-cert WII_CERT=wii-cert.pem WII_KEY=wii-key.pem'
	@echo '                    DS sign-in certificate chain and key, signed with your Wii'"'"'s'

secrets: $(addprefix $(SECRETS_DIR)/,$(SECRETS))
	@$(access)
	@$(call owner,$(addprefix $(SECRETS_DIR)/,$(SECRETS)))
	@echo 'Then set in .env:'
	@echo '  RENWSPY_SECRETS_DIR=$(abspath $(SECRETS_DIR))'
	@echo '  RENWSPY_PREAUTH_KEY_FILE=/secrets/preauth_key.pem'
	@echo '  RENWSPY_PASSWORD_KEY_FILE=/secrets/password_key'
	@echo '  RENWSPY_ADMIN_TOKEN_FILE=/secrets/admin_token'
	@echo '  RENWSPY_EA_LINK_TOKEN_FILE=/secrets/ea_link_token'
	@echo '  RENWSPY_WEB_AUTH_KEY_FILE=/secrets/web_auth_key.pem'
	@echo '  RENWSPY_WEB_PEER_KEY_FILE=/secrets/web_peer_key.pem'
	@echo 'Rei Nation needs a copy of ea_link_token: make bf2142-certs LINK_TOKEN=<path> there.'

# 512 bits: Battlefield 2142 cannot carry longer tickets.
$(SECRETS_DIR)/preauth_key.pem:
	@$(call genrsa,512)
$(SECRETS_DIR)/web_auth_key.pem $(SECRETS_DIR)/web_peer_key.pem:
	@$(call genrsa,1024)
$(SECRETS_DIR)/password_key $(SECRETS_DIR)/admin_token $(SECRETS_DIR)/ea_link_token:
	@$(token)

nas-cert: $(SECRETS_DIR)/nas_chain.pem
	@$(access)
	@$(call owner,$(SECRETS_DIR)/nas_key.pem $(SECRETS_DIR)/nas_chain.pem)
	@echo 'Then set in .env:'
	@echo '  RENWSPY_SECRETS_DIR=$(abspath $(SECRETS_DIR))'
	@echo '  RENWSPY_NAS_SSL_CERT=/secrets/nas_chain.pem'
	@echo '  RENWSPY_NAS_SSL_KEY=/secrets/nas_key.pem'

# A new key beside an existing chain would not match it.
$(SECRETS_DIR)/nas_key.pem:
	@[ ! -e $(SECRETS_DIR)/nas_chain.pem ] || { echo '$@ is missing but nas_chain.pem exists: restore the key or delete both'; exit 1; }
	@$(call genrsa,1024)

# nds-constrain't: a leaf for nas.nintendowifi.net signed by the Wii's client
# key with SHA-1, then the Wii certificate (docs/services/nas.md#certificate).
$(SECRETS_DIR)/nas_chain.pem: | $(SECRETS_DIR)/nas_key.pem
	@[ -n '$(WII_CERT)' ] && [ -n '$(WII_KEY)' ] || { echo 'set WII_CERT and WII_KEY (PEM)'; exit 1; }
	@(umask 077; cp '$(WII_CERT)' $(SECRETS_DIR)/wii.crt.tmp && cp '$(WII_KEY)' $(SECRETS_DIR)/wii.key.tmp)
	@cd $(SECRETS_DIR) && trap 'rm -f wii.crt.tmp wii.key.tmp nas.csr.tmp nas.crt.tmp' EXIT && \
		$(OPENSSL) req -new -key nas_key.pem -subj /CN=nas.nintendowifi.net -out nas.csr.tmp && \
		$(OPENSSL) x509 -req -in nas.csr.tmp -CA wii.crt.tmp -CAkey wii.key.tmp -sha1 -days 7300 \
			-set_serial "0x$$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')" -out nas.crt.tmp 2>/dev/null && \
		cat nas.crt.tmp wii.crt.tmp > nas_chain.pem.tmp && chmod 0444 nas_chain.pem.tmp && \
		mv nas_chain.pem.tmp nas_chain.pem
	@echo 'made $@'
