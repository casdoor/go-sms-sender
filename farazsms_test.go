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

func TestNewSmsClientFarazSms(t *testing.T) {
	client, err := NewSmsClient(FarazSms, "", "test-api-key", "3000505", "pattern-code")
	if err != nil {
		t.Fatalf("NewSmsClient() error = %v", err)
	}
	if _, ok := client.(*FarazSmsClient); !ok {
		t.Fatalf("NewSmsClient() returned %T, want *FarazSmsClient", client)
	}
}

func TestGetFarazSmsClientRequiresCredentials(t *testing.T) {
	if _, err := GetFarazSmsClient("", "3000505", "pattern-code", nil); err == nil {
		t.Fatal("GetFarazSmsClient() expected error for empty apiKey")
	}
	if _, err := GetFarazSmsClient("test-api-key", "", "pattern-code", nil); err == nil {
		t.Fatal("GetFarazSmsClient() expected error for empty lineNumber")
	}
}

func TestFarazSmsClientSendPattern(t *testing.T) {
	var gotPath string
	var gotAPIKey string
	var gotContentType string
	var gotAccept string
	var gotBody farazSmsPatternRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("Api-Key")
		gotContentType = r.Header.Get("Content-Type")
		gotAccept = r.Header.Get("Accept")

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("ReadAll() error = %v", err)
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("Unmarshal() error = %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"success","message":"","data":{"id":1,"type":"pattern","status":"in-queue"}}`))
	}))
	defer server.Close()

	client, err := NewSmsClient(FarazSms, "", "test-api-key", "3000505", "pattern-code", server.URL)
	if err != nil {
		t.Fatalf("NewSmsClient() error = %v", err)
	}

	err = client.SendMessage(map[string]string{"code": "123456"}, "+989121234567")
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}

	if gotPath != farazSmsPatternPath {
		t.Errorf("path = %q, want %q", gotPath, farazSmsPatternPath)
	}
	if gotAPIKey != "test-api-key" {
		t.Errorf("Api-Key = %q, want %q", gotAPIKey, "test-api-key")
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want %q", gotContentType, "application/json")
	}
	if gotAccept != "application/json" {
		t.Errorf("Accept = %q, want %q", gotAccept, "application/json")
	}
	if gotBody.Code != "pattern-code" {
		t.Errorf("code = %q, want %q", gotBody.Code, "pattern-code")
	}
	if gotBody.Recipient != "09121234567" {
		t.Errorf("recipient = %q, want %q", gotBody.Recipient, "09121234567")
	}
	if gotBody.LineNumber != "3000505" {
		t.Errorf("line_number = %q, want %q", gotBody.LineNumber, "3000505")
	}
	if gotBody.NumberFormat != "english" {
		t.Errorf("number_format = %q, want %q", gotBody.NumberFormat, "english")
	}
	if gotBody.Attributes["code"] != "123456" {
		t.Errorf("attributes[code] = %q, want %q", gotBody.Attributes["code"], "123456")
	}
}

func TestFarazSmsClientSendSimple(t *testing.T) {
	var gotPath string
	var gotBody farazSmsSimpleRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("ReadAll() error = %v", err)
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("Unmarshal() error = %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"success","message":"","data":{"id":2,"type":"simple","status":"in-queue"}}`))
	}))
	defer server.Close()

	client, err := GetFarazSmsClient("test-api-key", "3000505", "", []string{server.URL})
	if err != nil {
		t.Fatalf("GetFarazSmsClient() error = %v", err)
	}

	err = client.SendMessage(map[string]string{"content": "hello from faraz"}, "09121234567", "09120000000")
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}

	if gotPath != farazSmsSimplePath {
		t.Errorf("path = %q, want %q", gotPath, farazSmsSimplePath)
	}
	if gotBody.Text != "hello from faraz" {
		t.Errorf("text = %q, want %q", gotBody.Text, "hello from faraz")
	}
	if gotBody.LineNumber != "3000505" {
		t.Errorf("line_number = %q, want %q", gotBody.LineNumber, "3000505")
	}
	if gotBody.NumberFormat != "english" {
		t.Errorf("number_format = %q, want %q", gotBody.NumberFormat, "english")
	}
	if len(gotBody.Recipients) != 2 || gotBody.Recipients[0] != "09121234567" || gotBody.Recipients[1] != "09120000000" {
		t.Errorf("recipients = %#v, want [09121234567 09120000000]", gotBody.Recipients)
	}
}

func TestFarazSmsClientSendSimpleUsesCode(t *testing.T) {
	var gotBody farazSmsSimpleRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("ReadAll() error = %v", err)
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("Unmarshal() error = %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","message":""}`))
	}))
	defer server.Close()

	client, err := GetFarazSmsClient("test-api-key", "3000505", "", []string{server.URL})
	if err != nil {
		t.Fatalf("GetFarazSmsClient() error = %v", err)
	}

	if err := client.SendMessage(map[string]string{"code": "654321"}, "09121234567"); err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if !strings.Contains(gotBody.Text, "654321") {
		t.Errorf("text = %q, want it to contain the verification code", gotBody.Text)
	}
}

func TestFarazSmsClientAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":"error","data":null,"message":"Unauthorized"}`))
	}))
	defer server.Close()

	client, err := GetFarazSmsClient("bad-key", "3000505", "pattern-code", []string{server.URL})
	if err != nil {
		t.Fatalf("GetFarazSmsClient() error = %v", err)
	}

	err = client.SendMessage(map[string]string{"code": "123456"}, "09121234567")
	if err == nil {
		t.Fatal("SendMessage() expected error")
	}
	if !strings.Contains(err.Error(), "Unauthorized") {
		t.Errorf("SendMessage() error = %v, want Unauthorized", err)
	}
}

func TestFarazSmsClientMissingPhone(t *testing.T) {
	client, err := GetFarazSmsClient("test-api-key", "3000505", "pattern-code", nil)
	if err != nil {
		t.Fatalf("GetFarazSmsClient() error = %v", err)
	}

	if err := client.SendMessage(map[string]string{"code": "123456"}); err == nil {
		t.Fatal("SendMessage() expected error for missing phone number")
	}
}

func TestNormalizeFarazSmsPhone(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "09121234567", want: "09121234567"},
		{in: "+989121234567", want: "09121234567"},
		{in: "989121234567", want: "09121234567"},
		{in: "00989121234567", want: "09121234567"},
		{in: "9121234567", want: "09121234567"},
		{in: " 0912 123 4567 ", want: "09121234567"},
	}

	for _, tt := range tests {
		if got := normalizeFarazSmsPhone(tt.in); got != tt.want {
			t.Errorf("normalizeFarazSmsPhone(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
