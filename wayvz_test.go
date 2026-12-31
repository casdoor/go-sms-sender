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
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type wayvzCapture struct {
	method string
	path   string
	auth   string
	ctype  string
	body   wayvzRequest
}

func newWayvzServer(t *testing.T, status int, response string, capture *wayvzCapture) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if capture != nil {
			capture.method = r.Method
			capture.path = r.URL.Path
			capture.auth = r.Header.Get("Authorization")
			capture.ctype = r.Header.Get("Content-Type")
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, &capture.body); err != nil {
				t.Errorf("request body is not valid JSON: %v", err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return server
}

func newTestWayvzClient(t *testing.T, server *httptest.Server, sign string, template string) SmsClient {
	t.Helper()
	client, err := NewSmsClient(Wayvz, "", "sk_test_123", sign, template, server.URL)
	if err != nil {
		t.Fatalf("NewSmsClient returned an error: %v", err)
	}
	return client
}

const wayvzAccepted = `{"messages":[{"to":"+96170123456","messageId":"m1","status":{"groupName":"PENDING","name":"PENDING_ACCEPTED"}}]}`

func TestWayvzSendMessage(t *testing.T) {
	var capture wayvzCapture
	server := newWayvzServer(t, http.StatusOK, wayvzAccepted, &capture)
	client := newTestWayvzClient(t, server, "WAYVZ", "Your code is %s")

	if err := client.SendMessage(map[string]string{"code": "123456"}, "+96170123456", "+971501234567"); err != nil {
		t.Fatalf("SendMessage returned an error: %v", err)
	}

	if capture.method != http.MethodPost {
		t.Errorf("method = %q, want POST", capture.method)
	}
	if capture.path != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", capture.path)
	}
	if capture.auth != "Bearer sk_test_123" {
		t.Errorf("Authorization = %q, want Bearer sk_test_123", capture.auth)
	}
	if capture.ctype != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", capture.ctype)
	}
	if len(capture.body.Messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(capture.body.Messages))
	}
	m := capture.body.Messages[0]
	if m.Sender != "WAYVZ" {
		t.Errorf("sender = %q, want WAYVZ", m.Sender)
	}
	if m.Content.Text != "Your code is 123456" {
		t.Errorf("text = %q, want %q", m.Content.Text, "Your code is 123456")
	}
	if len(m.Destinations) != 2 || m.Destinations[0].To != "+96170123456" || m.Destinations[1].To != "+971501234567" {
		t.Errorf("destinations = %+v, want both numbers in order", m.Destinations)
	}
}

func TestWayvzTemplates(t *testing.T) {
	cases := []struct {
		template string
		want     string
	}{
		{"", "Your verification code is 4321"},
		{"Code: %s", "Code: 4321"},
		{"Use {code} to sign in", "Use 4321 to sign in"},
		{"Your code:", "Your code: 4321"},
		{"100% safe, code %s", "100% safe, code 4321"},
	}
	for _, tc := range cases {
		client := &WayvzClient{template: tc.template}
		if got := client.buildText("4321"); got != tc.want {
			t.Errorf("template %q: got %q, want %q", tc.template, got, tc.want)
		}
	}
}

func TestWayvzSenderFallsBackToAccessId(t *testing.T) {
	var capture wayvzCapture
	server := newWayvzServer(t, http.StatusOK, wayvzAccepted, &capture)
	client, err := NewSmsClient(Wayvz, "MyBrand", "sk_test_123", "", "%s", server.URL)
	if err != nil {
		t.Fatalf("NewSmsClient returned an error: %v", err)
	}
	if err = client.SendMessage(map[string]string{"code": "1"}, "+96170123456"); err != nil {
		t.Fatalf("SendMessage returned an error: %v", err)
	}
	if capture.body.Messages[0].Sender != "MyBrand" {
		t.Errorf("sender = %q, want MyBrand", capture.body.Messages[0].Sender)
	}
}

func TestWayvzDefaultBaseUrl(t *testing.T) {
	client, err := GetWayvzClient("", "sk_test_123", "WAYVZ", "", []string{"not-a-url"})
	if err != nil {
		t.Fatalf("GetWayvzClient returned an error: %v", err)
	}
	if client.baseUrl != "https://api.wayvzgroup.com" {
		t.Errorf("baseUrl = %q, want the default", client.baseUrl)
	}
}

func TestWayvzMissingConfig(t *testing.T) {
	if _, err := NewSmsClient(Wayvz, "", "", "WAYVZ", ""); err == nil {
		t.Error("expected an error for a missing API key")
	}
	if _, err := NewSmsClient(Wayvz, "", "sk_test_123", "", ""); err == nil {
		t.Error("expected an error for a missing sender ID")
	}
}

func TestWayvzMissingParameters(t *testing.T) {
	server := newWayvzServer(t, http.StatusOK, wayvzAccepted, nil)
	client := newTestWayvzClient(t, server, "WAYVZ", "%s")

	if err := client.SendMessage(map[string]string{}, "+96170123456"); err == nil {
		t.Error("expected an error for a missing code")
	}
	if err := client.SendMessage(map[string]string{"code": "1"}); err == nil {
		t.Error("expected an error for no phone number")
	}
	if err := client.SendMessage(map[string]string{"code": "1"}, " "); err == nil {
		t.Error("expected an error for a blank phone number")
	}
}

func TestWayvzApiError(t *testing.T) {
	server := newWayvzServer(t, http.StatusUnauthorized,
		`{"error":{"code":"invalid_api_key","message":"The API key is not valid","requestId":"req_42"}}`, nil)
	client := newTestWayvzClient(t, server, "WAYVZ", "%s")

	err := client.SendMessage(map[string]string{"code": "1"}, "+96170123456")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, part := range []string{"401", "invalid_api_key", "The API key is not valid", "req_42"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err.Error(), part)
		}
	}
}

func TestWayvzNonJsonError(t *testing.T) {
	server := newWayvzServer(t, http.StatusBadGateway, "Bad Gateway", nil)
	client := newTestWayvzClient(t, server, "WAYVZ", "%s")

	err := client.SendMessage(map[string]string{"code": "1"}, "+96170123456")
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("error = %v, want one naming status 502", err)
	}
}

func TestWayvzRejectedMessage(t *testing.T) {
	server := newWayvzServer(t, http.StatusOK,
		`{"messages":[{"to":"+96170123456","status":{"groupName":"PENDING","name":"PENDING_ACCEPTED"}},`+
			`{"to":"+1000","status":{"groupName":"REJECTED","name":"REJECTED_DESTINATION"},"error":{"code":"invalid_destination","description":"Invalid destination number"}}]}`, nil)
	client := newTestWayvzClient(t, server, "WAYVZ", "%s")

	err := client.SendMessage(map[string]string{"code": "1"}, "+96170123456", "+1000")
	if err == nil {
		t.Fatal("expected an error for a rejected number")
	}
	if !strings.Contains(err.Error(), "+1000 (Invalid destination number)") {
		t.Errorf("error %q does not name the rejected number", err.Error())
	}
	if strings.Contains(err.Error(), "+96170123456") {
		t.Errorf("error %q names an accepted number", err.Error())
	}
}

func TestWayvzUnreachable(t *testing.T) {
	server := newWayvzServer(t, http.StatusOK, wayvzAccepted, nil)
	client := newTestWayvzClient(t, server, "WAYVZ", "%s")
	server.Close()

	if err := client.SendMessage(map[string]string{"code": "1"}, "+96170123456"); err == nil {
		t.Error("expected an error when the API cannot be reached")
	}
}
