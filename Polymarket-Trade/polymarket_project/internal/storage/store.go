package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// UserConfig stores persisted user preferences across terminal restarts.
type UserConfig struct {
	Language             string `json:"language"` // "zh" or "en"
	Mode                 string `json:"mode"`     // "scan_paper", "scan_observe", "manual_paper", "demo_arb", "demo_leg"
	Capital              string `json:"capital"`
	MaxTradeUSD          string `json:"max_trade_usd"`
	MinEdgeBps           string `json:"min_edge_bps"`
	FixedShares          string `json:"fixed_shares"` // "0" or "" = dynamic optimal sizing
	MaxDailyLoss         string `json:"max_daily_loss"`
	MaxOpenPositions     int    `json:"max_open_positions"`
	EnableNegRiskYes     bool   `json:"enable_negrisk_yes"`
	EnableNegRiskNo      bool   `json:"enable_negrisk_no"`
	EnableNegRiskConvert bool   `json:"enable_negrisk_convert"`
	EnableThreshold      bool   `json:"enable_threshold"`
	ManualSlugA          string `json:"manual_slug_a"`
	ManualOutcomeA       string `json:"manual_outcome_a"`
	ManualSlugB          string `json:"manual_slug_b"`
	ManualOutcomeB       string `json:"manual_outcome_b"`
	ManualPayout         string `json:"manual_payout"`
}

func DefaultUserConfig() UserConfig {
	return UserConfig{
		Language:             "zh",
		Mode:                 "scan_paper",
		Capital:              "50",
		MaxTradeUSD:          "25",
		MinEdgeBps:           "15",
		FixedShares:          "0",
		MaxDailyLoss:         "5",
		MaxOpenPositions:     5,
		EnableNegRiskYes:     true,
		EnableNegRiskNo:      true,
		EnableNegRiskConvert: true,
		EnableThreshold:      true,
		ManualOutcomeA:       "No",
		ManualOutcomeB:       "No",
		ManualPayout:         "1",
	}
}

// Store handles persistent config and append-only JSONL telemetry logs.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) *Store {
	if dir == "" {
		dir = "data"
	}
	return &Store{dir: dir}
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) ensureDir() error {
	return os.MkdirAll(s.dir, 0o755)
}

func (s *Store) LoadConfig() UserConfig {
	cfg := DefaultUserConfig()
	raw, err := os.ReadFile(filepath.Join(s.dir, "config.json"))
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.Language != "zh" && cfg.Language != "en" {
		cfg.Language = "zh"
	}
	if cfg.MaxOpenPositions <= 0 {
		cfg.MaxOpenPositions = 5
	}
	return cfg
}

func (s *Store) SaveConfig(cfg UserConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureDir(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, "config.json"), raw, 0o644)
}

// AppendTrade appends a single structured trade record to data/trades.jsonl.
func (s *Store) AppendTrade(record any) error {
	return s.appendJSONL("trades.jsonl", record)
}

// AppendOpportunity appends a positive or near-miss opportunity sample to data/opportunities.jsonl.
func (s *Store) AppendOpportunity(record any) error {
	return s.appendJSONL("opportunities.jsonl", record)
}

func (s *Store) appendJSONL(filename string, record any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureDir(); err != nil {
		return err
	}
	wrapped := struct {
		Timestamp string `json:"ts"`
		Data      any    `json:"data"`
	}{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Data:      record,
	}
	line, err := json.Marshal(wrapped)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := os.OpenFile(filepath.Join(s.dir, filename), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(line)
	return err
}
