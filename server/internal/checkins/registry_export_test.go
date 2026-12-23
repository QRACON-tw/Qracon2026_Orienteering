package checkins

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// registerIssued appends one issued document to the JSON-lines file QRACON_REGISTRY_OUT (when set). The verification site
// is built from that file: it keeps only hashes of the code and the holder's name, so it can say whether a printed number
// was really issued without publishing anyone's name. Summary is the non-identifying content a forger would change.
func registerIssued(t *testing.T, code, kind, name, summary string) {
	t.Helper()
	path := os.Getenv("QRACON_REGISTRY_OUT")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	name, _, _ = strings.Cut(name, "・") // the site checks the real name; the printed 「姓名・暱稱」 is cut at the dot
	line, _ := json.Marshal(map[string]string{"code": code, "kind": kind, "name": name, "date": "2026-12-17", "summary": summary})
	if _, err := f.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
}

// registryOnly skips writing PDFs: used to rebuild the registry from the same input without re-rendering everything.
func registryOnly() bool { return os.Getenv("QRACON_REGISTRY_ONLY") != "" }

// issuedDoc is one entry of the certificate tool's seals.json (qv seal <year>): the code it issued for a document type
// and roster number, and the seal image carrying that code.
type issuedDoc struct{ Type, No, Name, Code, Seal string }

// loadIssued reads QRACON_SEALS_JSON when set. The batch exports then print the tool's codes and seals instead of
// computing their own, keyed by "type:no".
func loadIssued(t *testing.T) map[string]string {
	t.Helper()
	path := os.Getenv("QRACON_SEALS_JSON")
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var docs []issuedDoc
	if err := json.Unmarshal(raw, &docs); err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	for _, d := range docs {
		codes[d.Type+":"+d.No] = d.Code
		issuedSeals[d.Code] = filepath.Join(filepath.Dir(path), d.Seal)
	}
	return codes
}

// issuedCode returns the tool's code for a document, failing the export if the roster and the tool disagree.
func issuedCode(t *testing.T, codes map[string]string, typ, no, fallback string) string {
	t.Helper()
	if codes == nil {
		return fallback
	}
	code, ok := codes[typ+":"+no]
	if !ok {
		t.Fatalf("seals.json has no %s for roster number %s", typ, no)
	}
	return code
}

// writeRoster appends one person to the certificate tool's roster CSV (QRACON_ROSTER_OUT, when set).
func writeRoster(t *testing.T, no, name, nickname string, types ...string) {
	t.Helper()
	path := os.Getenv("QRACON_ROSTER_OUT")
	if path == "" {
		return
	}
	_, err := os.Stat(path)
	fresh := os.IsNotExist(err)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if fresh {
		_ = w.Write([]string{"no", "name", "nickname", "types"})
	}
	_ = w.Write([]string{no, strings.TrimSpace(name), strings.TrimSpace(nickname), strings.Join(types, "|")})
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
}
