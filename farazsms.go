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
	farazSmsDefaultEndpoint = "https://api.iranpayamak.com"
	farazSmsPatternPath     = "/ws/v1/sms/pattern"
	farazSmsSimplePath      = "/ws/v1/sms/simple"
	farazSmsNumberFormat    = "english"
)

type FarazSmsClient struct {
	apiKey     string
	lineNumber string
	pattern    string
	endpoint   string
	httpClient *http.Client
}

type farazSmsPatternRequest struct {
	Code         string            `json:"code"`
	Recipient    string            `json:"recipient"`
	Attributes   map[string]string `json:"attributes"`
	LineNumber   string            `json:"line_number"`
	NumberFormat string            `json:"number_format"`
}

type farazSmsSimpleRequest struct {
	Text         string   `json:"text"`
	Recipients   []string `json:"recipients"`
	LineNumber   string   `json:"line_number"`
	NumberFormat string   `json:"number_format"`
}

type farazSmsResponse struct {
	Status   string          `json:"status"`
	Message  json.RawMessage `json:"message"`
	Messages json.RawMessage `json:"messages"`
}

func GetFarazSmsClient(apiKey string, lineNumber string, patternCode string, other []string) (*FarazSmsClient, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("missing parameter: apiKey")
	}
	if lineNumber == "" {
		return nil, fmt.Errorf("missing parameter: lineNumber")
	}

	endpoint := farazSmsDefaultEndpoint
	if len(other) > 0 && other[0] != "" {
		endpoint = strings.TrimRight(other[0], "/")
	}

	return &FarazSmsClient{
		apiKey:     apiKey,
		lineNumber: lineNumber,
		pattern:    patternCode,
		endpoint:   endpoint,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}, nil
}

func (c *FarazSmsClient) SendMessage(param map[string]string, targetPhoneNumber ...string) error {
	if len(targetPhoneNumber) == 0 {
		return fmt.Errorf("missing parameter: targetPhoneNumber")
	}

	recipients := make([]string, 0, len(targetPhoneNumber))
	for _, phoneNumber := range targetPhoneNumber {
		normalized := normalizeFarazSmsPhone(phoneNumber)
		if normalized == "" {
			return fmt.Errorf("missing parameter: targetPhoneNumber")
		}
		recipients = append(recipients, normalized)
	}

	if c.pattern != "" {
		for _, recipient := range recipients {
			if err := c.sendPattern(param, recipient); err != nil {
				return err
			}
		}
		return nil
	}

	return c.sendSimple(param, recipients)
}

func (c *FarazSmsClient) sendPattern(param map[string]string, recipient string) error {
	attributes := map[string]string{}
	for key, value := range param {
		attributes[key] = value
	}

	payload := farazSmsPatternRequest{
		Code:         c.pattern,
		Recipient:    recipient,
		Attributes:   attributes,
		LineNumber:   c.lineNumber,
		NumberFormat: farazSmsNumberFormat,
	}

	return c.postJSON(farazSmsPatternPath, payload)
}

func (c *FarazSmsClient) sendSimple(param map[string]string, recipients []string) error {
	text, err := buildFarazSmsText(param)
	if err != nil {
		return err
	}

	payload := farazSmsSimpleRequest{
		Text:         text,
		Recipients:   recipients,
		LineNumber:   c.lineNumber,
		NumberFormat: farazSmsNumberFormat,
	}

	return c.postJSON(farazSmsSimplePath, payload)
}

func (c *FarazSmsClient) postJSON(path string, payload interface{}) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, c.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Api-Key", c.apiKey)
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

	return parseFarazSmsResponse(resp.StatusCode, respBody)
}

func parseFarazSmsResponse(statusCode int, respBody []byte) error {
	var result farazSmsResponse
	unmarshalErr := json.Unmarshal(respBody, &result)

	if statusCode < 200 || statusCode >= 300 {
		if unmarshalErr == nil {
			if message := farazSmsErrorMessage(result); message != "" {
				return fmt.Errorf("faraz sms request failed: %s", message)
			}
		}
		return fmt.Errorf("faraz sms request failed: status %d: %s", statusCode, strings.TrimSpace(string(respBody)))
	}

	if unmarshalErr != nil {
		return fmt.Errorf("faraz sms response parse failed: %v", unmarshalErr)
	}

	if result.Status != "" && result.Status != "success" {
		if message := farazSmsErrorMessage(result); message != "" {
			return fmt.Errorf("faraz sms request failed: %s", message)
		}
		return fmt.Errorf("faraz sms request failed: status %s", result.Status)
	}

	return nil
}

func farazSmsErrorMessage(result farazSmsResponse) string {
	if message := decodeFarazSmsMessage(result.Message); message != "" {
		return message
	}
	return decodeFarazSmsMessage(result.Messages)
}

func decodeFarazSmsMessage(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}

	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return strings.Join(list, ", ")
	}

	var fields map[string]interface{}
	if err := json.Unmarshal(raw, &fields); err == nil {
		parts := make([]string, 0, len(fields))
		for key, value := range fields {
			parts = append(parts, fmt.Sprintf("%s: %v", key, value))
		}
		return strings.Join(parts, ", ")
	}

	return strings.TrimSpace(string(raw))
}

func buildFarazSmsText(param map[string]string) (string, error) {
	if param != nil {
		if content := strings.TrimSpace(param["content"]); content != "" {
			return content, nil
		}
		if content := strings.TrimSpace(param["message"]); content != "" {
			return content, nil
		}
		if code := strings.TrimSpace(param["code"]); code != "" {
			return fmt.Sprintf("Your verification code is: %s", code), nil
		}
	}

	return "", fmt.Errorf("missing parameter: content")
}

func normalizeFarazSmsPhone(phoneNumber string) string {
	phoneNumber = strings.TrimSpace(phoneNumber)
	phoneNumber = strings.ReplaceAll(phoneNumber, " ", "")
	phoneNumber = strings.ReplaceAll(phoneNumber, "-", "")

	switch {
	case strings.HasPrefix(phoneNumber, "+98"):
		phoneNumber = "0" + phoneNumber[3:]
	case strings.HasPrefix(phoneNumber, "0098"):
		phoneNumber = "0" + phoneNumber[4:]
	case strings.HasPrefix(phoneNumber, "98") && len(phoneNumber) == 12:
		phoneNumber = "0" + phoneNumber[2:]
	case strings.HasPrefix(phoneNumber, "9") && len(phoneNumber) == 10:
		phoneNumber = "0" + phoneNumber
	}

	return phoneNumber
}
