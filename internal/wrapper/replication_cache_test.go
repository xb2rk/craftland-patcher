package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/store"
	"os"
	"path/filepath"
	"testing"
)

func TestReplicationProofPVZ(t *testing.T) {
	full := os.Getenv("FC_TEST_FULL")
	if full == "" {
		t.Skip("requires PVZ snapshot")
	}
	pinIntegrationGeneration(t, filepath.Join(filepath.Dir(full), editorGenDirName))
	checkReplicationProof(t, full)
}

func checkReplicationProof(t *testing.T, full string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "compiled")
	if err := store.CopyTreeDir(full, dir); err != nil {
		t.Fatal(err)
	}
	egen := filepath.Join(filepath.Dir(full), editorGenDirName)
	proof, cold, err := verifyReplication(generation.ProcessGeneration.Load(), dir, egen, nil)
	if err != nil || cold.Checked == 0 {
		t.Fatal(cold, err)
	}
	saveProof(filepath.Dir(dir), proof)
	proof = readProof(filepath.Dir(dir))
	_, warm, err := verifyReplication(generation.ProcessGeneration.Load(), dir, egen, proof)
	t.Log("cold", cold, "warm", warm)
	if err != nil || warm.Checked != 0 || warm.Reused != cold.Checked {
		t.Fatal(warm, err)
	}
	for gid := range proof.Graphs {
		path := filepath.Join(dir, gid)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Append a valid, unknown protobuf field to one wrapper.
		if err = os.WriteFile(path, append(data, 0x78, 0x01), 0644); err != nil {
			t.Fatal(err)
		}
		_, s, err := verifyReplication(generation.ProcessGeneration.Load(), dir, egen, proof)
		if err != nil || s.Checked != 1 || s.Reused != cold.Checked-1 {
			t.Fatal(s, err)
		}
		t.Log("single graph", s)
		break
	}
	if bad := os.Getenv("FC_TEST_BAD"); bad != "" {
		_, s, err := verifyReplication(generation.ProcessGeneration.Load(), bad, filepath.Join(filepath.Dir(bad), editorGenDirName), proof)
		if err == nil {
			t.Fatal("stale ID accepted")
		}
		t.Log("bad snapshot", s, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra.fccb"), []byte{0x12, 0}, 0644); err != nil {
		t.Fatal(err)
	}
	_, s, err := verifyReplication(generation.ProcessGeneration.Load(), dir, egen, proof)
	if err != nil || s.Reused != 0 || s.Checked != cold.Checked {
		t.Fatal(s, err)
	}
}

func TestProofCorruption(t *testing.T) {
	dir := t.TempDir()
	saveProof(dir, &replicationProof{Assemblies: "abc", Bindings: "binding", Graphs: map[string]string{"g": "digest"}})
	if readProof(dir) == nil {
		t.Fatal("proof missing")
	}
	file := filepath.Join(dir, proofFile)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-3] ^= 1
	if err = os.WriteFile(file, b, 0644); err != nil {
		t.Fatal(err)
	}
	if readProof(dir) != nil {
		t.Fatal("bad checksum accepted")
	}
}
