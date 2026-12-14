package casus

import (
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"
)

func example() Observations {
	return Observations{
		Schema: Schema, ArtifactBytes: 3, ResumedBytes: 1,
		ArtifactSHA256: digest([]byte("abc")), ReceivedSHA256: digest([]byte("abc")),
		InterruptionExit: 2, DuplicateExit: 1, DuplicateUnchanged: true, BadInputExit: 1,
		MissingVerdict: "unavailable", ConflictVerdict: "signed_mismatch", FinalVerdict: "reproduced",
	}
}

func TestEveryOutcomeMatters(t *testing.T) {
	if !Check(example()).Accepted {
		t.Fatal("complete matching observations rejected")
	}
	for name, change := range map[string]func(*Observations){
		"version":        func(o *Observations) { o.Schema = "other" },
		"empty artifact": func(o *Observations) { o.ArtifactBytes = 0 },
		"same invalid digests": func(o *Observations) {
			o.ArtifactSHA256 = strings.Repeat("z", 64)
			o.ReceivedSHA256 = o.ArtifactSHA256
		},
		"wrong receipt":     func(o *Observations) { o.ReceivedSHA256 = digest([]byte("wrong")) },
		"nothing resumed":   func(o *Observations) { o.ResumedBytes = 0 },
		"no work left":      func(o *Observations) { o.ResumedBytes = o.ArtifactBytes },
		"impossible offset": func(o *Observations) { o.ResumedBytes = o.ArtifactBytes + 1 },
		"interruption":      func(o *Observations) { o.InterruptionExit = 1 },
		"duplicate":         func(o *Observations) { o.DuplicateExit = 2 },
		"replacement":       func(o *Observations) { o.DuplicateUnchanged = false },
		"bad input":         func(o *Observations) { o.BadInputExit = 0 },
		"absent":            func(o *Observations) { o.MissingVerdict = "signed_mismatch" },
		"conflict":          func(o *Observations) { o.ConflictVerdict = "unverifiable" },
		"failed recovery":   func(o *Observations) { o.FinalVerdict = "unavailable" },
	} {
		t.Run(name, func(t *testing.T) {
			o := example()
			change(&o)
			if r := Check(o); r.Accepted || len(r.Failures) == 0 {
				t.Fatalf("bad observation accepted: %+v", r)
			}
		})
	}
}

func TestStrictInput(t *testing.T) {
	raw, err := json.Marshal(example())
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if got, err := Read(strings.NewReader(s + " \n")); err != nil || got != example() {
		t.Fatalf("round trip: %+v, %v", got, err)
	}
	for _, bad := range []string{
		"", "null", "[]", "{}", s[:len(s)-1], s + "{}", s + "!",
		s + strings.Repeat(" ", 16384), s + "\xff",
		`{"unknown":true,` + s[1:],
		`{"schema":"old",` + s[1:],
		`{"\u0073chema":"old",` + s[1:],
		strings.Replace(s, `"artifact_bytes":3,`, "", 1),
		strings.Replace(s, "artifact_bytes", "Artifact_bytes", 1),
		strings.Replace(s, `"artifact_bytes":3`, `"artifact_bytes":3.5`, 1),
		strings.Replace(s, "true", "null", 1),
		strings.Replace(s, "true", `"true"`, 1),
	} {
		if _, err := Read(strings.NewReader(bad)); err == nil {
			t.Fatalf("accepted malformed input %.130s", bad)
		}
	}
}

func TestDemo(t *testing.T) {
	first, err := Demo()
	if err != nil || !Check(first).Accepted {
		t.Fatalf("simulation: %+v, %v", first, err)
	}
	second, err := Demo()
	if err != nil || first != second {
		t.Fatalf("non-deterministic run: %+v, %v", second, err)
	}
}

func TestTamperingIsDistinctFromSignedConflict(t *testing.T) {
	a, b := fixtureKey("a"), fixtureKey("b")
	first, second := attest(a, []byte("original")), attest(b, []byte("modified"))
	second.signature[0] ^= 1
	if got := verdict(a.Public().(ed25519.PublicKey), b.Public().(ed25519.PublicKey), first, second); got != "unverifiable" {
		t.Fatalf("tampering got %s", got)
	}
}
