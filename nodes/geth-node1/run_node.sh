geth --datadir ./mychain1 \
  --networkid 2025 \
  --http --http.addr 127.0.0.1 --http.port 8545 \
  --ws --ws.port 8546 \
  --port 30303 \
  --authrpc.port 8551 \
  --http.api eth,web3,personal,net \
  --mine \
  --allow-insecure-unlock \
  --rpc.enabledeprecatedpersonal \
  console


