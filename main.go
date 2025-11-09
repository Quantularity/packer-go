package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/gin-gonic/gin"
)

func main() {
	ethRPC := getEnv("ETH_RPC_URL", "http://127.0.0.1:8545")

	// 連線到 Geth 節點
	client, err := ethclient.Dial(ethRPC)
	if err != nil {
		log.Fatalf("Failed to connect to Geth: %v", err)
	}
	fmt.Println("✅ Connected to Geth node")

	ipfsAPI := getEnv("IPFS_API_URL", "http://127.0.0.1:5001")
	ipfsCli, err := newIPFSClient(ipfsAPI)
	if err != nil {
		log.Fatalf("Failed to create IPFS client: %v", err)
	}
	fmt.Printf("✅ Connected to IPFS API at %s\n", ipfsCli.BaseURL())

	cidWriter, err := newCIDWriter(client, os.Getenv("ETH_PRIVATE_KEY"), os.Getenv("CID_RECEIVER_ADDRESS"))
	if err != nil {
		log.Fatalf("Failed to setup CID writer: %v", err)
	}
	fmt.Printf("📝 Using account %s for CID transactions\n", cidWriter.From().Hex())

	router := gin.Default()

	// 查最新區塊號
	router.GET("/block/latest", func(c *gin.Context) {
		number, err := client.BlockNumber(context.Background())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"latest_block": number})
	})

	// 查帳號餘額
	router.GET("/balance/:address", func(c *gin.Context) {
		addr := c.Param("address")
		account := common.HexToAddress(addr)
		balance, err := client.BalanceAt(context.Background(), account, nil)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		ether := new(big.Float).Quo(new(big.Float).SetInt(balance), big.NewFloat(1e18))
		c.JSON(http.StatusOK, gin.H{
			"address": addr,
			"balance": ether.String() + " ETH",
		})
	})

	// Ping API
	router.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Upload market data -> IPFS -> Record CID on chain
	router.POST("/market-data", func(c *gin.Context) {
		var req marketDataRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload", "details": err.Error()})
			return
		}

		payload, err := req.normalizedPayload()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		ctx := c.Request.Context()
		cid, err := ipfsCli.Add(ctx, "market-data.json", payload)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("ipfs add failed: %v", err)})
			return
		}

		txHash, err := cidWriter.StoreCID(ctx, cid)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("write cid to chain failed: %v", err)})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"cid":     cid,
			"tx_hash": txHash.Hex(),
		})
	})

	// Download market data from IPFS
	router.GET("/market-data/:cid", func(c *gin.Context) {
		cid := strings.TrimSpace(c.Param("cid"))
		if cid == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cid is required"})
			return
		}

		ctx := c.Request.Context()
		data, err := ipfsCli.Cat(ctx, cid)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("ipfs cat failed: %v", err)})
			return
		}

		c.Data(http.StatusOK, "application/json", data)
	})

	// 啟動 HTTP Server
	err = router.Run(":8881")
	if err != nil {
		log.Fatal(err)
	}
}

type marketDataRequest struct {
	Payload  json.RawMessage            `json:"payload" binding:"required"`
	Metadata map[string]any             `json:"metadata"`
	Source   map[string]any             `json:"source"`
	Tags     []string                   `json:"tags"`
	Raw      map[string]json.RawMessage `json:"raw"`
}

func (r *marketDataRequest) normalizedPayload() ([]byte, error) {
	var payload any
	if err := json.Unmarshal(r.Payload, &payload); err != nil {
		return nil, fmt.Errorf("payload must be valid JSON: %w", err)
	}

	record := map[string]any{
		"payload":    payload,
		"metadata":   r.Metadata,
		"source":     r.Source,
		"tags":       r.Tags,
		"ingestedAt": time.Now().UTC().Format(time.RFC3339Nano),
	}

	if len(r.Raw) > 0 {
		record["raw"] = r.Raw
	}

	return json.Marshal(record)
}

func getEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
