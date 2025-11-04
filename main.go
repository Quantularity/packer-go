package main

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"net/http"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/gin-gonic/gin"
)

func main() {
	// 連線到 Geth 節點
	client, err := ethclient.Dial("http://127.0.0.1:8545")
	if err != nil {
		log.Fatalf("Failed to connect to Geth: %v", err)
	}
	fmt.Println("✅ Connected to Geth node")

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

	// 啟動 HTTP Server
	err = router.Run(":8881")
	if err != nil {
		log.Fatal(err)
	}
}
