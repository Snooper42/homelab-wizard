package core

import (
	"encoding/json"
	"errors"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
)

// LogReport is the "problems" line of homelab problems <app> --json.
func LogReport(lines []string) (api.LogReport, error) {
	for _, line := range lines {
		var l struct {
			Type string        `json:"type"`
			Data api.LogReport `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "problems" {
			if l.Data.Problems == nil {
				l.Data.Problems = []logwatch.Problem{}
			}
			return l.Data, nil
		}
	}
	return api.LogReport{}, errors.New("its log could not be looked through")
}
