package storage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// UserConfig stores persisted user preferences across terminal restarts.
type UserConfig struct {
	Language             string `json:"language"` // "zh" or "en"
	Mode                 string `json:"mode"`     // "scan_paper", "scan_observe", "manual_paper", "live_scan", "demo_arb", "demo_leg"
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
	EnableMakerTaker     bool   `json:"enable_maker_taker"`
	EnableExternalData   bool   `json:"enable_external_data"`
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
		EnableMakerTaker:     true,
		EnableExternalData:   true,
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

// TelemetryReport summarizes recorded opportunities.jsonl and trades.jsonl for quantitative review.
type TelemetryReport struct {
	OppSamples     int
	PositiveOpps   int
	FeeErasedOpps  int
	MakerOpps      int
	BestNetEdgeBps float64
	BestEvent      string
	TradeRecords   int
}

// AnalyzeTelemetry scans data/opportunities.jsonl and data/trades.jsonl and returns a summary report.
func (s *Store) AnalyzeTelemetry() (TelemetryReport, error) {
	rep := TelemetryReport{BestNetEdgeBps: -99999}
	if f, err := os.Open(filepath.Join(s.dir, "opportunities.jsonl")); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			var row struct {
				Data struct {
					Kind         string  `json:"kind"`
					EventTitle   string  `json:"event_title"`
					NetEdgeBps   float64 `json:"net_edge_bps,string"`
					RejectReason string  `json:"reject_reason"`
					Executable   bool    `json:"executable"`
				} `json:"data"`
			}
			if json.Unmarshal(sc.Bytes(), &row) != nil {
				continue
			}
			rep.OppSamples++
			if row.Data.Executable {
				rep.PositiveOpps++
			}
			if row.Data.RejectReason == "FEE_ERASED_EDGE" {
				rep.FeeErasedOpps++
			}
			if row.Data.Kind == "MK-HYB" {
				rep.MakerOpps++
			}
			if row.Data.NetEdgeBps > rep.BestNetEdgeBps {
				rep.BestNetEdgeBps = row.Data.NetEdgeBps
				rep.BestEvent = fmt.Sprintf("[%s] %s", row.Data.Kind, row.Data.EventTitle)
			}
		}
	}
	if f, err := os.Open(filepath.Join(s.dir, "trades.jsonl")); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if len(sc.Bytes()) > 2 {
				rep.TradeRecords++
			}
		}
	}
	return rep, nil
}
