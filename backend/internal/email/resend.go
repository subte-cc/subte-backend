package email

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type ResendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
}

func SendVerificationEmail(apiKey, from, to, token, baseURL string) error {
	url := "https://api.resend.com/emails"

	verificationLink := fmt.Sprintf("%s/verify?token=%s", baseURL, token)

	body := ResendRequest{
		From:    from,
		To:      []string{to},
		Subject: "Verify your email at subte.cc",
		Text:    fmt.Sprintf("Hello\n\nClick this link to open the verification page at subte.cc:\n%s\n\nThen click the \"Verify account\" button to verify your email.", verificationLink),
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("resend api error: status code %d", resp.StatusCode)
	}

	return nil
}
