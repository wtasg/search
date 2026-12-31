package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONFormatterNoANSI(t *testing.T) {
	var buf bytes.Buffer
	payload := StatusPayload{
		DatabasePath:   "/tmp/search.db",
		TotalFiles:     10,
		FilesSize:      1024,
		FilesSizeHuman: "1.0 KB",
		IndexSize:      4096,
		IndexSizeHuman: "4.0 KB",
		Features: []FeatureState{
			{Name: "react_ui", Enabled: false, Source: "default"},
		},
	}

	if err := (JSONFormatter{}).WriteJSON(&buf, payload); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	if strings.Contains(buf.String(), "\033[") {
		t.Fatalf("JSON output must not contain ANSI escapes: %q", buf.String())
	}

	var decoded StatusPayload
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if decoded.TotalFiles != 10 || len(decoded.Features) != 1 {
		t.Fatalf("unexpected decoded payload: %+v", decoded)
	}
}
