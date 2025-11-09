package main

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	// Transaction defaults
	defaultGasPrice        = 1_000_000_000 // 1 gwei
	defaultBlockGasLimit   = 30_000_000    // 30M gas
	minTransactionGasLimit = 21_000        // Minimum gas for a transaction
	gasPerDataByte         = 200           // Gas cost per byte of data

	// Timeouts
	chainIDTimeout     = 5 * time.Second
	transactionTimeout = 30 * time.Second
)

var (
	// Error messages (simple)
	errEmptyPrivateKey = errors.New("ETH_PRIVATE_KEY is required")
	errEmptyCID        = errors.New("cid is empty")
)

// CIDStorage defines the interface for storing CIDs on blockchain
type CIDStorage interface {
	StoreCID(ctx context.Context, cid string) (common.Hash, error)
}

// ethereumCIDWriter implements CIDStorage for Ethereum blockchain
type ethereumCIDWriter struct {
	client     *ethclient.Client
	privateKey *ecdsa.PrivateKey
	from       common.Address
	to         common.Address
	chainID    *big.Int
	mu         sync.Mutex
}

// newCIDWriter creates a new Ethereum CID writer with the given configuration
func newCIDWriter(client *ethclient.Client, privateKeyHex string, toAddress string) (*ethereumCIDWriter, error) {
	if privateKeyHex == "" {
		return nil, errEmptyPrivateKey
	}

	privateKey, from, err := parsePrivateKey(privateKeyHex)
	if err != nil {
		return nil, err
	}

	to := parseToAddress(toAddress, from)

	chainID, err := fetchChainID(client)
	if err != nil {
		return nil, err
	}

	return &ethereumCIDWriter{
		client:     client,
		privateKey: privateKey,
		from:       from,
		to:         to,
		chainID:    chainID,
	}, nil
}

// parsePrivateKey parses the hex-encoded private key and derives the from address
func parsePrivateKey(privateKeyHex string) (*ecdsa.PrivateKey, common.Address, error) {
	keyHex := strings.TrimPrefix(privateKeyHex, "0x")
	privateKey, err := crypto.HexToECDSA(keyHex)
	if err != nil {
		return nil, common.Address{}, fmt.Errorf("parse private key: %w", err)
	}

	publicKey := privateKey.Public()
	pubKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, common.Address{}, fmt.Errorf("unexpected public key type: %T", publicKey)
	}

	from := crypto.PubkeyToAddress(*pubKeyECDSA)
	return privateKey, from, nil
}

// parseToAddress determines the destination address, defaulting to from if empty
func parseToAddress(toAddress string, from common.Address) common.Address {
	if strings.TrimSpace(toAddress) == "" {
		return from
	}
	return common.HexToAddress(toAddress)
}

// fetchChainID retrieves the chain ID from the Ethereum client
func fetchChainID(client *ethclient.Client) (*big.Int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), chainIDTimeout)
	defer cancel()

	chainID, err := client.ChainID(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch chain id: %w", err)
	}
	return chainID, nil
}

// StoreCID stores a CID on the Ethereum blockchain by embedding it in transaction data
func (w *ethereumCIDWriter) StoreCID(ctx context.Context, cid string) (common.Hash, error) {
	if cid == "" {
		return common.Hash{}, errEmptyCID
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, transactionTimeout)
	defer cancel()

	nonce, err := w.fetchNonce(ctx)
	if err != nil {
		return common.Hash{}, err
	}

	gasPrice := w.getGasPrice(ctx)
	payload := []byte(cid)
	gasLimit := w.estimateGasLimit(ctx, payload, gasPrice)

	tx := types.NewTransaction(nonce, w.to, big.NewInt(0), gasLimit, gasPrice, payload)
	signedTx, err := w.signTransaction(tx)
	if err != nil {
		return common.Hash{}, err
	}

	if err := w.client.SendTransaction(ctx, signedTx); err != nil {
		return common.Hash{}, fmt.Errorf("send transaction: %w", err)
	}

	return signedTx.Hash(), nil
}

// fetchNonce retrieves the pending nonce for the sender address
func (w *ethereumCIDWriter) fetchNonce(ctx context.Context) (uint64, error) {
	nonce, err := w.client.PendingNonceAt(ctx, w.from)
	if err != nil {
		return 0, fmt.Errorf("fetch nonce: %w", err)
	}
	return nonce, nil
}

// getGasPrice suggests a gas price, falling back to default if unavailable
func (w *ethereumCIDWriter) getGasPrice(ctx context.Context) *big.Int {
	gasPrice, err := w.client.SuggestGasPrice(ctx)
	if err != nil {
		return big.NewInt(defaultGasPrice)
	}
	return gasPrice
}

// estimateGasLimit calculates the gas limit for the transaction
func (w *ethereumCIDWriter) estimateGasLimit(ctx context.Context, payload []byte, gasPrice *big.Int) uint64 {
	blockGasLimit := w.getBlockGasLimit(ctx)

	callMsg := ethereum.CallMsg{
		From:     w.from,
		To:       &w.to,
		Gas:      0,
		GasPrice: gasPrice,
		Value:    big.NewInt(0),
		Data:     payload,
	}

	gasLimit, err := w.client.EstimateGas(ctx, callMsg)
	if err != nil {
		fmt.Printf("Estimated gas limit error: %v\n", err)
		return w.calculateFallbackGasLimit(payload)
	}

	return w.cappedGasLimit(gasLimit, blockGasLimit)
}

// getBlockGasLimit retrieves the current block gas limit
func (w *ethereumCIDWriter) getBlockGasLimit(ctx context.Context) uint64 {
	header, err := w.client.HeaderByNumber(ctx, nil)
	if err != nil || header == nil {
		return defaultBlockGasLimit
	}
	return header.GasLimit
}

// calculateFallbackGasLimit computes a conservative gas limit when estimation fails
func (w *ethereumCIDWriter) calculateFallbackGasLimit(payload []byte) uint64 {
	return minTransactionGasLimit + uint64(len(payload))*gasPerDataByte
}

// cappedGasLimit ensures the gas limit is within acceptable bounds
func (w *ethereumCIDWriter) cappedGasLimit(gasLimit, blockGasLimit uint64) uint64 {
	if gasLimit >= blockGasLimit {
		if blockGasLimit > minTransactionGasLimit {
			return blockGasLimit - 1
		}
		return blockGasLimit
	}

	if gasLimit < minTransactionGasLimit {
		return minTransactionGasLimit
	}

	return gasLimit
}

// signTransaction signs the transaction with the writer's private key
func (w *ethereumCIDWriter) signTransaction(tx *types.Transaction) (*types.Transaction, error) {
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(w.chainID), w.privateKey)
	if err != nil {
		return nil, fmt.Errorf("sign transaction: %w", err)
	}
	return signedTx, nil
}

// From returns the sender address
func (w *ethereumCIDWriter) From() common.Address {
	return w.from
}
