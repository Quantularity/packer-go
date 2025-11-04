# ============================
# Geth 1.16+ Compatible Makefile
# ============================

DATADIR = ./mychain
ACCOUNT = 0xc581a08EAdd6922a1cd9aE44832a16f516eF4B60
GENESIS = genesis.json
NETWORK_ID = 2025
MODE ?= dev  # 預設 dev，可改成 pos: make run MODE=pos

# 建立 signer 帳號
init-signer:
	geth --datadir $(DATADIR) account new

# 初始化 PoS genesis（只在 MODE=pos 時使用）
init:
ifeq ($(MODE),pos)
	geth --datadir $(DATADIR) init $(GENESIS)
else
	@echo "Skipping init for dev mode (no genesis needed)"
endif

# 啟動節點
run:
ifeq ($(MODE),dev)
	@echo "🚀 Running in DEV mode..."
	geth --dev --http --http.api eth,web3,personal,miner,net console
else
	@echo "🚀 Running in PoS mode..."
	geth --datadir $(DATADIR) \
	  --networkid $(NETWORK_ID) \
	  --http --http.addr 0.0.0.0 --http.port 8545 \
	  --http.api eth,net,web3,personal \
	  --allow-insecure-unlock \
	  console
endif

# 清除資料
clean:
	rm -rf $(DATADIR)
