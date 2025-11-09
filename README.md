# packer-go

將數據打包寫到區塊鍊的 API Server

## 專案架構

本專案採用 **Clean Architecture** 設計，將業務邏輯與實作細節分離：

### 核心模組

#### 1. Domain Layer (介面定義)
- **`CIDStorage`** - 區塊鏈 CID 存儲介面
- **`IPFSStorage`** - IPFS 操作介面

#### 2. Repository Layer (實作)
- **`ethereumCIDWriter`** - Ethereum 區塊鏈交易處理
  - 實作 `CIDStorage` 介面
  - 負責交易簽署、gas 估算、nonce 管理
  - 位置：[cid_writer.go](cid_writer.go)

- **`httpIPFSClient`** - IPFS HTTP API 客戶端
  - 實作 `IPFSStorage` 介面
  - 負責上傳與下載 IPFS 內容
  - 位置：[ipfs_client.go](ipfs_client.go)

### 代碼特點

- **常數定義**：所有魔術數字和字串都已提取為命名常數
- **錯誤處理**：使用 `errors.New()` 定義錯誤變數，並用 `%w` 包裝錯誤鏈
- **函數分解**：每個函數專注於單一職責，易於測試和維護
- **文檔完整**：所有公開函數都有清晰的文檔註釋

## 完成項目
- [x] geth 起兩個節點
- [x] 兩個節點互相看到
- [x] 起 packer-go
- [x] packer-go 呼叫 `/block/latest` 拿到節點數量資訊

## 待辦事項
- [ ] 做 docker-compose.yml 方便佈署
- [ ] 建立區塊鍊上的帳號 (address)
- [ ] 用 geth admin 發起交易
- [ ] 用 packer-go 發起交易
- [ ] 打包一筆上鍊

## API 端點

### 區塊鏈查詢
- **GET** `/block/latest` - 查詢最新區塊號
- **GET** `/balance/:address` - 查詢帳戶餘額

### 數據上傳與查詢
- **POST** `/market-data` - 上傳市場數據到 IPFS 並記錄 CID 到區塊鏈
  - 請求格式：
    ```json
    {
      "payload": { "symbol": "ETHUSD", "price": 3100.42, "ts": 1730822400 },
      "metadata": { "source": "demo" },
      "tags": ["market", "price"],
      "source": { "exchange": "binance" }
    }
    ```
  - 回應格式：
    ```json
    {
      "cid": "QmXxx...",
      "tx_hash": "0xabc..."
    }
    ```

- **GET** `/market-data/:cid` - 從 IPFS 下載指定 CID 的數據

### 健康檢查
- **GET** `/ping` - 服務健康檢查

## 快速開始

### 環境需求
- Go 1.21+
- IPFS Daemon
- Geth 節點（或其他 Ethereum 兼容節點）

### 生成測試帳號

在開始之前，您需要一個 Ethereum 帳號。可以使用內建的帳號生成工具：

```bash
# 使用帳號生成工具
go run script/generate-account/main.go
```

輸出範例：
```
Private Key: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
Address: 0x1234567890123456789012345678901234567890
```

**重要提醒**：
- 生成的私鑰需要妥善保管，不要洩漏
- 這是測試用工具，生產環境請使用安全的金鑰管理方案
- 新帳號需要先充值才能發送交易

### 環境變數配置

```bash
# 必填：Ethereum 私鑰（不含 0x 前綴）
# 使用上述工具生成，或使用現有帳號的私鑰
export ETH_PRIVATE_KEY=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

# 選填：指定接收交易的地址（預設為私鑰對應地址）
export CID_RECEIVER_ADDRESS=0xYourReceiverAddress

# 選填：服務端點（有預設值）
export ETH_RPC_URL=http://127.0.0.1:8545
export IPFS_API_URL=http://127.0.0.1:5001
```

### 啟動流程

1. **生成帳號（首次使用）**
   ```bash
   # 生成新帳號
   go run script/generate-account/main.go

   # 複製輸出的私鑰，並設置環境變數
   export ETH_PRIVATE_KEY=<生成的私鑰>
   ```

2. **啟動 IPFS Daemon**
   ```bash
   ipfs daemon
   ```

3. **啟動 Geth 節點**
   ```bash
   # 啟動節點 1
   cd nodes/geth-node1
   ./run_node.sh

   # 啟動節點 2（另一個終端）
   cd nodes/geth-node2
   ./run_node.sh
   ```

4. **為帳號充值（首次使用）**

   新生成的帳號沒有餘額，需要先充值才能發送交易。在測試環境中，可以使用以下方式：

   ```bash
   # 方法 1: 使用 Geth 控制台從預先資金的帳號轉帳
   geth attach nodes/geth-node1/geth.ipc
   > eth.sendTransaction({
       from: eth.accounts[0],
       to: "0x<您的地址>",
       value: web3.toWei(100, "ether")
     })

   # 方法 2: 如果使用開發網路，可以用預分配的帳號
   # 在 genesis.json 中配置 alloc 字段預先分配餘額
   ```

   驗證餘額：
   ```bash
   curl http://127.0.0.1:8881/balance/<您的地址>
   ```

5. **啟動 API Server**
   ```bash
   go run .
   ```

   成功啟動後會看到：
   ```
   ✅ Connected to Geth node
   ✅ Connected to IPFS API at http://127.0.0.1:5001
   📝 Using account 0x... for CID transactions
   ```

6. **測試上傳數據**
   ```bash
   curl -X POST http://127.0.0.1:8881/market-data \
     -H "Content-Type: application/json" \
     -d '{
       "payload": {"symbol": "ETHUSD", "price": 3100.42, "ts": 1730822400},
       "metadata": {"source": "demo"}
     }'
   ```

   成功回應範例：
   ```json
   {
     "cid": "QmYwAPJzv5CZsnA625s3Xf2nemtYgPpHdWEz79ojWnPbdG",
     "tx_hash": "0x1a2b3c4d5e6f7g8h9i0j1k2l3m4n5o6p7q8r9s0t1u2v3w4x5y6z7a8b9c0d1e2f"
   }
   ```

7. **驗證數據**
   ```bash
   # 使用返回的 CID 查詢
   curl http://127.0.0.1:8881/market-data/<返回的CID>
   ```

   查詢到的數據會包含原始 payload 和自動添加的 metadata：
   ```json
   {
     "payload": {"symbol": "ETHUSD", "price": 3100.42, "ts": 1730822400},
     "metadata": {"source": "demo"},
     "ingestedAt": "2024-01-01T12:00:00.000000000Z"
   }
   ```

## 工具說明

### 帳號生成工具

專案提供了 Ethereum 帳號生成工具，可用於快速創建測試帳號。

**位置**：`script/generate-account/main.go`

**使用方法**：
```bash
go run script/generate-account/main.go
```

**輸出說明**：
- **Private Key**：私鑰（64 個十六進位字符），用於簽署交易
- **Address**：帳號地址（0x 開頭的 40 個十六進位字符），用於接收轉帳

**注意事項**：
- 每次運行都會生成全新的隨機帳號
- 請妥善保管生成的私鑰，不要分享給他人
- 生產環境建議使用硬體錢包或專業的金鑰管理服務
- 新帳號初始餘額為 0，需要轉入測試幣才能使用

**安全建議**：
- 測試環境和生產環境使用不同的帳號
- 不要將私鑰提交到版本控制系統
- 使用環境變數或安全的配置管理工具儲存私鑰

## 開發指南

### 項目結構

```
packer-go/
├── main.go                        # HTTP API 服務入口
├── cid_writer.go                  # Ethereum CID 存儲實作
├── ipfs_client.go                 # IPFS 客戶端實作
├── script/
│   └── generate-account/
│       └── main.go                # Ethereum 帳號生成工具
└── nodes/                         # Geth 節點配置
    ├── geth-node1/
    │   ├── genesis.json          # 創世區塊配置
    │   └── run_node.sh           # 節點啟動腳本
    └── geth-node2/
        ├── genesis.json
        └── run_node.sh
```

