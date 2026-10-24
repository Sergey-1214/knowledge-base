package workerserviceclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	jwt "github.com/golang-jwt/jwt/v5"
)

type Client struct {
	baseURL    string
	jwtSecret  string
	httpClient *http.Client
}

func NewClient(baseURL, jwtSecret string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		jwtSecret:  jwtSecret,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) GetSimilarity(
	ctx context.Context,
	prompt string,
	userID uuid.UUID,
) (*domain.GetSimilarityResponse, error) {
	u, err := url.Parse(c.baseURL + "/processing")
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}

	query := u.Query()
	query.Set("prompt", prompt)
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		u.String(),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   userID.String(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
	})
	accessToken, err := token.SignedString([]byte(c.jwtSecret))
	if err != nil {
		return nil, fmt.Errorf("sign processing token: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"processing service returned status %d",
			resp.StatusCode,
		)
	}

	var result domain.GetSimilarityResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}
