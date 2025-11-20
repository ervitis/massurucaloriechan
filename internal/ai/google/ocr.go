package google

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/ervitis/massurucaloriechan/internal/config"
	genai "google.golang.org/genai"
)

type Predict struct {
	cli *genai.Client
}

type Request struct {
	req      *genai.Content
	contents []*genai.Content
	cli      *Predict
}

type Response struct {
	TotalCalories float64 `json:"total_cal"`
	Items         []struct {
		Name     string  `json:"name"`
		Quantity float64 `json:"quantity"`
		Calories float64 `json:"calories"`
	} `json:"items"`
}

func NewPredictClient(ctx context.Context, cfg *config.Config) (*Predict, error) {
	cli, err := genai.NewClient(
		ctx,
		&genai.ClientConfig{
			APIKey:  cfg.AI.GenAIKey,
			Backend: genai.BackendGeminiAPI,
		},
	)
	if err != nil {
		return nil, err
	}
	return &Predict{
		cli: cli,
	}, nil
}

func (o *Predict) Request(customMsg string, image []byte) *Request {
	prompt := `You are a precise Japanese nutrition calculator using MEXT DB.
User description: "%s"

Return ONLY this exact JSON (no markdown, no extra text):
{"total_cal":450,"items":[{"name":"gohan","quantity":150,"calories":222},{"name":"natto","quantity":50,"calories":88}]}
- Names in romaji
- Quantity in grams
- Calories in kcal
- total_cal = exact sum of item calories`
	if customMsg != "" {
		prompt = fmt.Sprintf(prompt, customMsg)
	} else {
		prompt = fmt.Sprintf(prompt, "none")
	}
	return &Request{
		cli: o,
		contents: []*genai.Content{
			genai.NewContentFromParts(
				[]*genai.Part{
					genai.NewPartFromBytes(image, "image/jpeg"),
					genai.NewPartFromText(prompt),
				},
				genai.RoleUser,
			),
		},
	}
}

func (o *Request) Do(ctx context.Context) (*Response, error) {
	resp, err := o.cli.cli.Models.GenerateContent(
		ctx,
		"gemini-2.5-flash-lite",
		o.contents,
		nil,
	)
	if err != nil {
		return nil, err
	}
	predictionText := strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(resp.Text(), "```"), "```json"))
	log.Println(predictionText)

	var caloriesData Response
	if err := json.Unmarshal([]byte(predictionText), &caloriesData); err != nil {
		return nil, err
	}

	return &caloriesData, nil
}
