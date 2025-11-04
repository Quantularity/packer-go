geth --datadir ./mychain2 \
  --networkid 2025 \
  --http --http.addr 127.0.0.1 --http.port 8547 \
  --ws --ws.port 8548 \
  --port 30304 \
  --authrpc.port 8552 \
  --http.api eth,web3,personal,net \
  console