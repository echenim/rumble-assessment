package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"
)

var (
	mockData = DefaultMockTransactions()
	logger   *zap.Logger
)

// Transaction represents a single transaction.
// PAN data type is string so we can mask it safely
type Transaction struct {
	ID                  int    `json:"id"`
	Amount              int    `json:"amount"`
	MessageType         string `json:"conversation_type"`
	CreatedAt           string `json:"created_at"`
	TransactionID       int    `json:"transaction_id"`
	PAN                 string `json:"pan"`
	TransactionCategory string `json:"transaction_category"`
	PostedTimeStamp     string `json:"posted_timestamp"`
	postedTimestamp     *time.Time
	TransactionType     string `json:"transaction_type"`
	SendingAccount      int    `json:"sending_account"`
	ReceivingAccount    int    `json:"receiving_account"`
	TransactionNote     string `json:"transaction_note"`
}

// MaskPAN masks all but the last 4 digits of the PAN.
func MaskPAN(pan string) string {
	if len(pan) <= 4 {
		return pan
	}
	return strings.Repeat("*", len(pan)-4) + pan[len(pan)-4:]
}

// LoadTransactions loads transactions from file, URL, or defaults.
func LoadTransactions(source string) ([]Transaction, error) {
	if source == "" {
		logger.Info("No transaction source provided; using mock data")
		return DefaultMockTransactions(), nil
	}
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		logger.Info("Loading transactions from URL", zap.String("url", source))
		resp, err := http.Get(source)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch from URL: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP error: %s", resp.Status)
		}
		return decodeTransactions(resp.Body)
	}
	// Otherwise treat as file path
	logger.Info("Loading transactions from file", zap.String("file", source))
	file, err := os.Open(source)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()
	return decodeTransactions(file)
}

// decodeTransactions decodes JSON from an io.Reader.
func decodeTransactions(r io.Reader) ([]Transaction, error) {
	var txs []Transaction
	if err := json.NewDecoder(r).Decode(&txs); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	return txs, nil
}

func main() {
	// Initialize zap logger
	var err error
	logger, err = zap.NewProduction()
	if err != nil {
		logFallback("failed to initialize zap logger", err)
		os.Exit(1)
	}
	defer logger.Sync()

	source := flag.String("transactions", "", "Path or URL to transactions JSON")
	flag.Parse()

	transactions, err := LoadTransactions(*source)
	if err != nil {
		logger.Fatal("Error loading transactions", zap.Error(err))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/mocktransactions", GetTransactions)
	mux.HandleFunc("/transactions", GetTransactionsHandler(transactions))
	mux.HandleFunc("/transactions/sorted", GetSortedTransactionsHandler(transactions))

	srv := &http.Server{
		Addr:    ":8000",
		Handler: mux,
	}

	// Graceful shutdown setup
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("Server listening", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("Server error", zap.Error(err))
		}
	}()

	// Wait for interrupt
	<-ctx.Done()
	stop()
	logger.Info("Shutting down server gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Fatal("Server forced to shutdown", zap.Error(err))
	}

	logger.Info("Server stopped")
}

// GetTransactions serves mock JSON data
func GetTransactions(w http.ResponseWriter, r *http.Request) {
	logger.Info("Serving mock transactions")
	_, err := fmt.Fprint(w, "Current Transactions:\n")
	if err != nil {
		logger.Error("Failed to write mock transaction header", zap.Error(err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	err = json.NewEncoder(w).Encode(mockData)
	if err != nil {
		logger.Error("Failed to encode mock transactions", zap.Error(err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
}

// Handler for /transactions
func GetTransactionsHandler(transactions []Transaction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger.Info("Serving transactions")
		safeTxs := maskAll(transactions)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(safeTxs)
	}
}

// Handler for /transactions/sorted
func GetSortedTransactionsHandler(transactions []Transaction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger.Info("Serving sorted transactions")
		safeTxs := maskAll(transactions)
		sort.Slice(safeTxs, func(i, j int) bool {
			ti, _ := time.Parse(time.RFC3339, safeTxs[i].PostedTimeStamp)
			tj, _ := time.Parse(time.RFC3339, safeTxs[j].PostedTimeStamp)
			return tj.Before(ti)
		})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(safeTxs)
	}
}

// maskAll masks PAN for all transactions
func maskAll(txs []Transaction) []Transaction {
	result := make([]Transaction, len(txs))
	for i, tx := range txs {
		tx.PAN = MaskPAN(tx.PAN)
		result[i] = tx
	}
	return result
}

// Fallback logger if zap fails to init
func logFallback(msg string, err error) {
	fmt.Fprintf(os.Stderr, "[FALLBACK-LOG] %s: %v\n", msg, err)
}

// DefaultMockTransactions returns static mock data
func DefaultMockTransactions() []Transaction {
	return []Transaction{
		{
			ID:                  1,
			Amount:              2750,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-01T09:21:15+00:00",
			TransactionID:       110,
			PAN:                 "4080230386144446",
			TransactionCategory: "Grocery",
			PostedTimeStamp:     "2025-06-01T09:21:15+00:00",
			TransactionType:     "POS",
			SendingAccount:      50012,
			ReceivingAccount:    110902,
			TransactionNote:     "Whole Foods Market",
		},
		{
			ID:                  2,
			Amount:              8499,
			MessageType:         "Credit",
			CreatedAt:           "2025-06-02T14:17:42+00:00",
			TransactionID:       112,
			PAN:                 "5166697943434128",
			TransactionCategory: "Travel",
			PostedTimeStamp:     "2025-06-02T14:17:42+00:00",
			TransactionType:     "Refund",
			SendingAccount:      59400,
			ReceivingAccount:    1234500,
			TransactionNote:     "Air Canada Refund",
		},
		{
			ID:                  3,
			Amount:              50000,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-05T16:48:10+00:00",
			TransactionID:       117,
			PAN:                 "5488452462266852",
			TransactionCategory: "ATM",
			PostedTimeStamp:     "2025-06-05T16:48:10+00:00",
			TransactionType:     "Withdrawal",
			SendingAccount:      77302,
			ReceivingAccount:    21809,
			TransactionNote:     "ATM #48211 Granville Street",
		},
		{
			ID:                  4,
			Amount:              12059,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-07T11:15:05+00:00",
			TransactionID:       118,
			PAN:                 "4954335252282726",
			TransactionCategory: "Automotive",
			PostedTimeStamp:     "2025-06-07T11:15:05+00:00",
			TransactionType:     "POS",
			SendingAccount:      93839,
			ReceivingAccount:    9233020,
			TransactionNote:     "Quick Lube Service",
		},
		{
			ID:                  5,
			Amount:              7999,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-10T13:20:00+00:00",
			TransactionID:       121,
			PAN:                 "4844085301308048",
			TransactionCategory: "Household",
			PostedTimeStamp:     "2025-06-10T13:20:00+00:00",
			TransactionType:     "POS",
			SendingAccount:      10018,
			ReceivingAccount:    9222020,
			TransactionNote:     "IKEA Furniture",
		},
		{
			ID:                  6,
			Amount:              14200,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-12T18:05:30+00:00",
			TransactionID:       133,
			PAN:                 "4090070794938361",
			TransactionCategory: "Electronics",
			PostedTimeStamp:     "2025-06-12T18:05:30+00:00",
			TransactionType:     "POS",
			SendingAccount:      93339,
			ReceivingAccount:    9233021,
			TransactionNote:     "Best Buy Canada",
		},
		{
			ID:                  7,
			Amount:              3200,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-03T10:45:24+00:00",
			TransactionID:       124,
			PAN:                 "4807678678904632",
			TransactionCategory: "Cryptocurrency",
			PostedTimeStamp:     "2025-06-03T10:45:24+00:00",
			TransactionType:     "Purchase",
			SendingAccount:      83839,
			ReceivingAccount:    9233020,
			TransactionNote:     "Coinbase Buy ETH",
		},
		{
			ID:                  8,
			Amount:              2899,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-11T20:30:00+00:00",
			TransactionID:       144,
			PAN:                 "4673062314928753",
			TransactionCategory: "Food and Beverage",
			PostedTimeStamp:     "2025-06-11T20:30:00+00:00",
			TransactionType:     "POS",
			SendingAccount:      8569,
			ReceivingAccount:    533020,
			TransactionNote:     "The Keg Steakhouse",
		},
		{
			ID:                  9,
			Amount:              1999,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-08T08:00:00+00:00",
			TransactionID:       190,
			PAN:                 "5109473381765575",
			TransactionCategory: "Internet Services",
			PostedTimeStamp:     "2025-06-08T08:00:00+00:00",
			TransactionType:     "Subscription",
			SendingAccount:      63639,
			ReceivingAccount:    4233010,
			TransactionNote:     "Netflix Monthly Fee",
		},
		{
			ID:                  10,
			Amount:              6500,
			MessageType:         "Debit",
			CreatedAt:           "2025-06-15T12:10:30+00:00",
			TransactionID:       209,
			PAN:                 "5158563621617519",
			TransactionCategory: "Health Services",
			PostedTimeStamp:     "2025-06-15T12:10:30+00:00",
			TransactionType:     "POS",
			SendingAccount:      13839,
			ReceivingAccount:    244020,
			TransactionNote:     "Green Leaf Pharmacy",
		},
	}
}
