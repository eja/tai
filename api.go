// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model,omitempty"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type responseTimings struct {
	PromptN            int     `json:"prompt_n"`
	PromptMS           float64 `json:"prompt_ms"`
	PromptPerSecond    float64 `json:"prompt_per_second"`
	PredictedN         int     `json:"predicted_n"`
	PredictedMS        float64 `json:"predicted_ms"`
	PredictedPerSecond float64 `json:"predicted_per_second"`
}

type responseUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Timings *responseTimings `json:"timings,omitempty"`
	Usage   *responseUsage   `json:"usage,omitempty"`
}

type streamResponse struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Timings *responseTimings `json:"timings,omitempty"`
	Usage   *responseUsage   `json:"usage,omitempty"`
}

type speedStats struct {
	prefillTPS float64
	prefillEst bool
	ttftMS     float64
	genTPS     float64
	genEst     bool
}

type updateEvent struct {
	when   time.Time
	reqID  int
	kind   string
	delta  string
	detail string
	stats  *speedStats
}

func (e *updateEvent) When() time.Time {
	return e.when
}

func (e *updateEvent) SetWhen(w time.Time) {
	e.when = w
}

func buildStats(reqStart time.Time, firstTok time.Time, doneAt time.Time, chunks int, timings *responseTimings, usage *responseUsage, final bool) *speedStats {
	s := &speedStats{}
	var ttft time.Duration
	var genDur time.Duration
	if !firstTok.IsZero() {
		ttft = firstTok.Sub(reqStart)
		if ttft > 0 {
			s.ttftMS = float64(ttft.Microseconds()) / 1000.0
		}
		if doneAt.After(firstTok) {
			genDur = doneAt.Sub(firstTok)
		}
	}
	if timings != nil && timings.PromptPerSecond > 0 {
		s.prefillTPS = timings.PromptPerSecond
	} else if timings != nil && timings.PromptN > 0 && timings.PromptMS > 0 {
		s.prefillTPS = float64(timings.PromptN) / (timings.PromptMS / 1000.0)
	} else if usage != nil && usage.PromptTokens > 0 && ttft > 0 {
		s.prefillTPS = float64(usage.PromptTokens) / ttft.Seconds()
		s.prefillEst = true
	}
	if timings != nil && timings.PredictedPerSecond > 0 {
		s.genTPS = timings.PredictedPerSecond
	} else if timings != nil && timings.PredictedN > 0 && timings.PredictedMS > 0 {
		s.genTPS = float64(timings.PredictedN) / (timings.PredictedMS / 1000.0)
	} else if final && usage != nil && usage.CompletionTokens > 0 && genDur > 0 {
		s.genTPS = float64(usage.CompletionTokens) / genDur.Seconds()
		s.genEst = true
	} else if chunks > 1 && genDur > 0 {
		s.genTPS = float64(chunks) / genDur.Seconds()
		s.genEst = true
	}
	if s.prefillTPS == 0 && s.ttftMS == 0 && s.genTPS == 0 {
		return nil
	}
	return s
}

func formatStats(s *speedStats) string {
	if s == nil {
		return ""
	}
	var parts []string
	if s.prefillTPS > 0 {
		prefix := ""
		if s.prefillEst {
			prefix = "~"
		}
		parts = append(parts, fmt.Sprintf("pp %s%.1f tk/s", prefix, s.prefillTPS))
	} else if s.ttftMS > 0 {
		parts = append(parts, fmt.Sprintf("ttft %.0fms", s.ttftMS))
	}
	if s.genTPS > 0 {
		prefix := ""
		if s.genEst {
			prefix = "~"
		}
		parts = append(parts, fmt.Sprintf("tg %s%.1f tk/s", prefix, s.genTPS))
	}
	return strings.Join(parts, " | ")
}

func streamChat(ctx context.Context, reqID int, apiURL string, apiKey string, modelName string, history []chatMessage, postEvent func(tcell.Event) error) {
	post := func(kind string, delta string, detail string, stats *speedStats) {
		_ = postEvent(&updateEvent{
			when:   time.Now(),
			reqID:  reqID,
			kind:   kind,
			delta:  delta,
			detail: detail,
			stats:  stats,
		})
	}
	payload, err := json.Marshal(chatRequest{Model: modelName, Messages: history, Stream: true})
	if err != nil {
		post("error", "", err.Error(), nil)
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(apiURL), bytes.NewReader(payload))
	if err != nil {
		post("error", "", err.Error(), nil)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	reqStart := time.Now()
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		post("error", "", err.Error(), nil)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		detail := strings.TrimSpace(string(body))
		if detail == "" {
			detail = resp.Status
		}
		post("error", "", fmt.Sprintf("HTTP %d: %s", resp.StatusCode, detail), nil)
		return
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			post("error", "", err.Error(), nil)
			return
		}
		var parsed chatResponse
		if err := json.Unmarshal(body, &parsed); err != nil {
			post("error", "", err.Error(), nil)
			return
		}
		if len(parsed.Choices) == 0 {
			post("error", "", "no choices in response", nil)
			return
		}
		stats := buildStats(reqStart, time.Time{}, time.Now(), 0, parsed.Timings, parsed.Usage, true)
		post("delta", parsed.Choices[0].Message.Content, "", stats)
		post("done", "", "", stats)
		return
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var firstTok time.Time
	var lastTimings *responseTimings
	var lastUsage *responseUsage
	chunks := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var parsed streamResponse
		if err := json.Unmarshal([]byte(data), &parsed); err != nil {
			continue
		}
		if parsed.Timings != nil {
			lastTimings = parsed.Timings
		}
		if parsed.Usage != nil {
			lastUsage = parsed.Usage
		}
		if len(parsed.Choices) == 0 {
			continue
		}
		delta := parsed.Choices[0].Delta.Content
		if delta == "" {
			delta = parsed.Choices[0].Message.Content
		}
		if delta != "" {
			now := time.Now()
			if firstTok.IsZero() {
				firstTok = now
			}
			chunks++
			post("delta", delta, "", buildStats(reqStart, firstTok, now, chunks, lastTimings, lastUsage, false))
		}
	}
	if ctx.Err() != nil {
		return
	}
	if err := scanner.Err(); err != nil {
		post("error", "", err.Error(), nil)
		return
	}
	post("done", "", "", buildStats(reqStart, firstTok, time.Now(), chunks, lastTimings, lastUsage, true))
}
