package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/model"
)

func TestClientSettingsDefaultsAndBounds(t *testing.T) {
	s := newSvc(t)
	// settings saved by an older version: no client limits, no history retention
	old := `{"app_name":"X","default_lang":"en","retention":{"samples_days":5,"runs_days":5,"logs_days":5,"audit_days":5,"max_samples":2000}}`
	s.DB.Save(&model.Setting{Key: "settings", Value: old})
	st := s.Settings()
	if st.Client != DefaultClientLimits() || st.Retention.ClientHistoryDays != 90 || st.Retention.SamplesDays != 5 || st.AppName != "X" {
		t.Fatalf("defaults not applied: %+v", st)
	}
	st.Client.ResponseBytes = 60 << 20
	err := s.SaveSettings(st)
	if se, ok := err.(*Error); !ok || se.Errors["client.response_bytes"] == "" {
		t.Fatalf("60 MiB response limit must be refused: %v", err)
	}
	st.Client.ResponseBytes = 8 << 20
	st.Client.MaxTimeout = 0
	if err := s.SaveSettings(st); err == nil {
		t.Fatal("zero timeout must be refused")
	}
	st.Client.MaxTimeout = DefaultClientLimits().MaxTimeout
	st.Retention.ClientHistoryDays = 30
	if err := s.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	// export/import round trip keeps the fields
	b, _ := json.Marshal(s.Export())
	var back Bundle
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Settings.Client.ResponseBytes != 8<<20 || back.Settings.Retention.ClientHistoryDays != 30 {
		t.Fatalf("round trip lost fields: %+v", back.Settings)
	}
	// an old bundle without the client limits imports with the defaults
	var oldB Bundle
	if err := json.Unmarshal([]byte(`{"kind":"github.com/jniltinho/reqfire/export","settings":`+old+`}`), &oldB); err != nil {
		t.Fatal(err)
	}
	if oldB.Settings.Client.RealtimeDuration.D() != 10*time.Minute {
		t.Fatalf("old bundle: %+v", oldB.Settings.Client)
	}
}
