// Package casus checks observed outcomes of a transfer and reproduction drill.
// It cannot authenticate the observer or establish that a drill was run.
package casus

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const Schema = "casus/observations/v1"

type Observations struct {
	Schema             string `json:"schema"`
	ArtifactBytes      int64  `json:"artifact_bytes"`
	ArtifactSHA256     string `json:"artifact_sha256"`
	ReceivedSHA256     string `json:"received_sha256"`
	ResumedBytes       int64  `json:"resumed_bytes"`
	InterruptionExit   int    `json:"interruption_exit"`
	DuplicateExit      int    `json:"duplicate_exit"`
	DuplicateUnchanged bool   `json:"duplicate_unchanged"`
	BadInputExit       int    `json:"bad_input_exit"`
	MissingVerdict     string `json:"missing_verdict"`
	ConflictVerdict    string `json:"conflict_verdict"`
	FinalVerdict       string `json:"final_verdict"`
}

// Read requires one bounded object with every field present exactly once.
// A map of destinations avoids the case-insensitive field matching of ordinary
// Go struct decoding. Token decodes escaped keys before the duplicate check.
func Read(r io.Reader) (Observations, error) {
	const limit = 16 << 10
	var o Observations
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return o, err
	}
	if len(data) > limit || !utf8.Valid(data) {
		return o, errors.New("expected UTF-8 observations within 16 KiB")
	}
	fields := map[string]any{
		"schema": &o.Schema, "artifact_bytes": &o.ArtifactBytes,
		"artifact_sha256": &o.ArtifactSHA256, "received_sha256": &o.ReceivedSHA256,
		"resumed_bytes": &o.ResumedBytes, "interruption_exit": &o.InterruptionExit,
		"duplicate_exit": &o.DuplicateExit, "duplicate_unchanged": &o.DuplicateUnchanged,
		"bad_input_exit": &o.BadInputExit, "missing_verdict": &o.MissingVerdict,
		"conflict_verdict": &o.ConflictVerdict, "final_verdict": &o.FinalVerdict,
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if first, err := d.Token(); err != nil || first != json.Delim('{') {
		return o, errors.New("expected one observations object")
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return Observations{}, err
		}
		name, ok := key.(string)
		if !ok || fields[name] == nil {
			return Observations{}, errors.New("unknown or duplicate observation field")
		}
		var raw json.RawMessage
		if d.Decode(&raw) != nil || string(raw) == "null" || json.Unmarshal(raw, fields[name]) != nil {
			return Observations{}, fmt.Errorf("invalid value for %s", name)
		}
		delete(fields, name)
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') || len(fields) != 0 {
		return Observations{}, errors.New("incomplete observations")
	}
	if _, err := d.Token(); err != io.EOF {
		return Observations{}, errors.New("unexpected data after observations")
	}
	return o, nil
}

type Result struct {
	Accepted     bool         `json:"accepted"`
	Observations Observations `json:"observations"`
	Failures     []string     `json:"failures"`
}

// Check returns all failed expectations in a stable order.
func Check(o Observations) Result {
	failures := []string{}
	require := func(ok bool, problem string) {
		if !ok {
			failures = append(failures, problem)
		}
	}
	_, err := hex.DecodeString(o.ArtifactSHA256)
	require(o.Schema == Schema, "unsupported observations schema")
	require(o.ArtifactBytes > 0, "artifact must be nonempty")
	require(len(o.ArtifactSHA256) == 64 && err == nil && strings.ToLower(o.ArtifactSHA256) == o.ArtifactSHA256, "invalid artifact SHA-256")
	require(o.ReceivedSHA256 == o.ArtifactSHA256, "received bytes differ from the approved artifact")
	require(o.InterruptionExit == 2, "transfer did not report a controlled interruption")
	require(o.ResumedBytes > 0 && o.ResumedBytes < o.ArtifactBytes, "resume must reuse a proper prefix")
	require(o.DuplicateExit == 1, "duplicate publication was not refused")
	require(o.DuplicateUnchanged, "duplicate publication changed the destination")
	require(o.BadInputExit == 1, "corrupt input was not rejected")
	require(o.MissingVerdict == "unavailable", "missing worker was not reported as unavailable")
	require(o.ConflictVerdict == "signed_mismatch", "conflicting signed results were not distinguished")
	require(o.FinalVerdict == "reproduced", "final comparison did not reproduce the result")
	return Result{Accepted: len(failures) == 0, Observations: o, Failures: failures}
}
