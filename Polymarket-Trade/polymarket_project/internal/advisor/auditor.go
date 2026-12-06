package advisor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"Polymarket/internal/polymarket"
)

// AuditFinding summarizes an asynchronous resolution-rule risk audit on a Polymarket event.
type AuditFinding struct {
	EventSlug  string    `json:"event_slug"`
	EventTitle string    `json:"event_title"`
	Severity   string    `json:"severity"` // "HIGH", "MEDIUM", "OK"
	Summary    string    `json:"summary"`
	Source     string    `json:"source"` // "HEURISTIC" or "LLM"
	AuditedAt  time.Time `json:"audited_at"`
}

// RuleAuditor performs strictly ASYNC / OFFLINE resolution-rule auditing (never in the execution hot path!).
// Runs deterministic UMA-dispute trap heuristics for free, and optionally calls any OpenAI-compatible LLM when AI_API_KEY is set.
type RuleAuditor struct {
	apiBase string
	apiKey  string
	model   string
	http    *http.Client
}

func NewRuleAuditor() *RuleAuditor {
	base := strings.TrimSpace(os.Getenv("AI_API_BASE"))
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	model := strings.TrimSpace(os.Getenv("AI_MODEL"))
	if model == "" {
		model = "gpt-4o-mini"
	}
	return &RuleAuditor{
		apiBase: strings.TrimRight(base, "/"),
		apiKey:  strings.TrimSpace(os.Getenv("AI_API_KEY")),
		model:   model,
		http:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (a *RuleAuditor) LLMEnabled() bool { return a.apiKey != "" }

// AuditEvents inspects active events for UMA resolution traps / ambiguous wording and returns risk flags + findings.
func (a *RuleAuditor) AuditEvents(ctx context.Context, events []polymarket.Event) (map[string]string, []AuditFinding) {
	riskFlags := make(map[string]string)
	var findings []AuditFinding
	now := time.Now()

	for _, ev := range events {
		sev, reason := heuristicAudit(ev)
		if sev == "HIGH" {
			riskFlags[ev.Slug] = reason
		}
		if sev != "OK" {
			findings = append(findings, AuditFinding{
				EventSlug:  ev.Slug,
				EventTitle: ev.Title,
				Severity:   sev,
				Summary:    reason,
				Source:     "HEURISTIC",
				AuditedAt:  now,
			})
		}
	}

	// If user configured AI_API_KEY, run an async LLM batch audit on top 6 NegRisk events to detect subtle wording traps.
	if a.LLMEnabled() && len(events) > 0 {
		llmFlags, llmFindings := a.runLLMAudit(ctx, events[:min(6, len(events))])
		for slug, reason := range llmFlags {
			riskFlags[slug] = reason
		}
		findings = append(llmFindings, findings...)
	}
	return riskFlags, findings
}

func heuristicAudit(ev polymarket.Event) (string, string) {
	if ev.NegRisk && ev.NegRiskAugmented {
		return "HIGH", "Augmented NegRisk: unnamed/Other outcomes can invalidate Yes-basket payout"
	}
	missingSrc := 0
	for _, m := range ev.Markets {
		if !m.AcceptingOrders || m.Closed {
			continue
		}
		if strings.TrimSpace(m.ResolutionSource) == "" && !strings.Contains(strings.ToLower(m.Description), "official") {
			missingSrc++
		}
		lowDesc := strings.ToLower(m.Description)
		if strings.Contains(lowDesc, "sole discretion") || strings.Contains(lowDesc, "consensus of credible reporting") {
			return "MEDIUM", "Subjective/credible-reporting UMA resolution clause"
		}
	}
	if len(ev.Markets) > 0 && missingSrc == len(ev.Markets) {
		return "MEDIUM", "No explicit primary resolutionSource URL in metadata"
	}
	return "OK", ""
}

func (a *RuleAuditor) runLLMAudit(ctx context.Context, events []polymarket.Event) (map[string]string, []AuditFinding) {
	var sb strings.Builder
	sb.WriteString("Audit these Polymarket events for arbitrage-breaking resolution traps (ambiguous sources, partial voiding, non-exclusive outcomes). Return strict JSON array: [{\"slug\":\"...\",\"risk\":\"HIGH|OK\",\"reason\":\"...\"}].\n")
	for _, ev := range events {
		desc := ""
		if len(ev.Markets) > 0 {
			desc = ev.Markets[0].Description
			if len(desc) > 260 {
				desc = desc[:260]
			}
		}
		sb.WriteString(fmt.Sprintf("- slug=%s title=%q negRisk=%t desc=%q\n", ev.Slug, ev.Title, ev.NegRisk, desc))
	}

	reqBody := map[string]any{
		"model":       a.model,
		"temperature": 0,
		"messages": []map[string]string{
			{"role": "system", "content": "You are a Polymarket UMA resolution-rule risk auditor. Respond ONLY with a compact JSON array."},
			{"role": "user", "content": sb.String()},
		},
	}
	raw, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.apiBase+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return nil, nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)

	resp, err := a.http.Do(req)
	if err != nil {
		return nil, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, nil
	}
	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&completion); err != nil || len(completion.Choices) == 0 {
		return nil, nil
	}

	content := strings.TrimSpace(completion.Choices[0].Message.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	var parsed []struct {
		Slug   string `json:"slug"`
		Risk   string `json:"risk"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &parsed); err != nil {
		return nil, nil
	}

	flags := make(map[string]string)
	var findings []AuditFinding
	now := time.Now()
	for _, p := range parsed {
		if strings.EqualFold(p.Risk, "HIGH") && p.Slug != "" {
			flags[p.Slug] = p.Reason
			findings = append(findings, AuditFinding{
				EventSlug: p.Slug,
				Severity:  "HIGH",
				Summary:   p.Reason,
				Source:    "LLM",
				AuditedAt: now,
			})
		}
	}
	return flags, findings
}
