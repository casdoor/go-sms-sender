// Copyright 2026 The Casdoor Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package go_sms_sender

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	wayvzDefaultBaseUrl  = "https://api.wayvzgroup.com"
	wayvzMessagesPath    = "/v1/messages"
	wayvzDefaultTemplate = "Your verification code is %s"
	wayvzStatusRejected  = "REJECTED"
)

// WayvzClient sends SMS through the WAYVZ SMS API (https://api.wayvzgroup.com/docs).
//
// API keys that start with sk_test_ use the WAYVZ sandbox: the request is
// validated and answered like a live one, but nothing is delivered or charged.
type WayvzClient struct {
	apiKey     string
	sender     string
	template   string
	baseUrl    string
	httpClient *http.Client
}

type wayvzDestination struct {
	To string `json:"to"`
}

type wayvzContent struct {
	Text string `json:"text"`
}

type wayvzMessage struct {
	Sender       string             `json:"sender"`
	Destinations []wayvzDestination `json:"destinations"`
	Content      wayvzContent       `json:"content"`
}

type wayvzRequest struct {
	Messages []wayvzMessage `json:"messages"`
}

type wayvzMessageResult struct {
	To     string `json:"to"`
	Status struct {
		GroupName string `json:"groupName"`
		Name      string `json:"name"`
	} `json:"status"`
	Error *struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	} `json:"error"`
}

type wayvzResponse struct {
	Messages []wayvzMessageResult `json:"messages"`
}

type wayvzErrorResponse struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestId string `json:"requestId"`
	} `json:"error"`
}

// GetWayvzClient returns a WAYVZ SMS client.
//
//   - accessId: optional; used as the sender ID when sign is empty
//   - accessKey: the WAYVZ API key (sk_live_... or sk_test_...)
//   - sign: the sender ID shown to recipients
//   - template: the message text, with %s or {code} where the code goes;
//     when empty, "Your verification code is %s" is used
//   - other: optional; other[0] overrides the API base URL
func GetWayvzClient(accessId string, accessKey string, sign string, template string, other []string) (*WayvzClient, error) {
	apiKey := strings.TrimSpace(accessKey)
	if apiKey == "" {
		return nil, fmt.Errorf("missing parameter: accessKey (WAYVZ API key)")
	}

	sender := strings.TrimSpace(sign)
	if sender == "" {
		sender = strings.TrimSpace(accessId)
	}
	if sender == "" {
		return nil, fmt.Errorf("missing parameter: sign (WAYVZ sender ID)")
	}

	baseUrl := wayvzDefaultBaseUrl
	if len(other) > 0 && strings.HasPrefix(strings.TrimSpace(other[0]), "http") {
		baseUrl = strings.TrimSpace(other[0])
	}

	return &WayvzClient{
		apiKey:     apiKey,
		sender:     sender,
		template:   template,
		baseUrl:    strings.TrimRight(baseUrl, "/"),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}, nil
}

func (c *WayvzClient) buildText(code string) string {
	template := c.template
	if strings.TrimSpace(template) == "" {
		template = wayvzDefaultTemplate
	}

	switch {
	case strings.Contains(template, "%s"):
		return strings.Replace(template, "%s", code, 1)
	case strings.Contains(template, "{code}"):
		return strings.Replace(template, "{code}", code, 1)
	default:
		return template + " " + code
	}
}

// SendMessage sends one SMS with the code in param["code"] to every target phone number.
// Phone numbers should be in international format, for example +971501234567.
func (c *WayvzClient) SendMessage(param map[string]string, targetPhoneNumber ...string) error {
	code, ok := param["code"]
	if !ok {
		return fmt.Errorf("missing parameter: code")
	}

	destinations := make([]wayvzDestination, 0, len(targetPhoneNumber))
	for _, number := range targetPhoneNumber {
		number = strings.TrimSpace(number)
		if number != "" {
			destinations = append(destinations, wayvzDestination{To: number})
		}
	}
	if len(destinations) == 0 {
		return fmt.Errorf("missing parameter: targetPhoneNumber")
	}

	body, err := json.Marshal(wayvzRequest{
		Messages: []wayvzMessage{
			{
				Sender:       c.sender,
				Destinations: destinations,
				Content:      wayvzContent{Text: c.buildText(code)},
			},
		},
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, c.baseUrl+wayvzMessagesPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var apiErr wayvzErrorResponse
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Code != "" {
			if apiErr.Error.RequestId != "" {
				return fmt.Errorf("WAYVZ API returned status %d: %s: %s (requestId: %s)", resp.StatusCode, apiErr.Error.Code, apiErr.Error.Message, apiErr.Error.RequestId)
			}
			return fmt.Errorf("WAYVZ API returned status %d: %s: %s", resp.StatusCode, apiErr.Error.Code, apiErr.Error.Message)
		}
		return fmt.Errorf("WAYVZ API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var result wayvzResponse
	if err = json.Unmarshal(respBody, &result); err != nil {
		return fmt.Errorf("WAYVZ API returned an unreadable response: %s", string(respBody))
	}

	var rejected []string
	for _, m := range result.Messages {
		if m.Status.GroupName != wayvzStatusRejected {
			continue
		}
		reason := m.Status.Name
		if m.Error != nil && m.Error.Description != "" {
			reason = m.Error.Description
		}
		rejected = append(rejected, fmt.Sprintf("%s (%s)", m.To, reason))
	}
	if len(rejected) > 0 {
		return fmt.Errorf("WAYVZ API rejected %d message(s): %s", len(rejected), strings.Join(rejected, ", "))
	}

	return nil
}
