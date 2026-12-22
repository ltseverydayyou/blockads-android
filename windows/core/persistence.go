package blockadswin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"sync"
)

// decodeState decodes into a detached value, preserving defaults for missing
// fields but never letting a malformed file partially mutate live settings.
func decodeState(raw []byte, dst any) error {
	target := reflect.ValueOf(dst)
	if target.Kind() != reflect.Pointer || target.IsNil() {
		return fmt.Errorf("invalid state destination")
	}
	t := target.Elem()
	if t.Kind() == reflect.Struct && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("missing state")
	}
	candidate := reflect.New(t.Type())
	initial, err := json.Marshal(dst)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(initial, candidate.Interface()); err != nil {
		return err
	}
	if err = json.Unmarshal(raw, candidate.Interface()); err != nil {
		return err
	}
	t.Set(candidate.Elem())
	return nil
}

func (m *Manager) loadJSON(path string, dst any) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if err = decodeState(raw, dst); err == nil {
		return
	}
	log.Printf("invalid local state file %s: %v", filepath.Base(path), err)
	// A user clearing their query history must never restore old log data.
	if filepath.Base(path) == "dns_logs.json" || filepath.Base(path) == "logs.json" {
		return
	}
	previous, err := os.ReadFile(path + ".last-good")
	if err != nil {
		return
	}
	if err = decodeState(previous, dst); err != nil {
		return
	}
	if err = atomicWriteJSONBytes(path, previous); err != nil {
		log.Printf("state recovery write failed: %v", err)
	}
}

var stateDiskMu sync.Mutex

func writeJSON(path string, v any) error {
	stateDiskMu.Lock()
	defer stateDiskMu.Unlock()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteJSONBytes(path, data)
}

// Keep the last valid local settings/filter/rule state in the same private
// application directory; these are not portable exports. DNS logs, proxy and
// DNS recovery files, API tokens and CA files never use this helper.
func writeStateJSON(path string, v any) error {
	stateDiskMu.Lock()
	defer stateDiskMu.Unlock()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	previous, err := os.ReadFile(path)
	if err == nil {
		var old = reflect.New(reflect.TypeOf(v))
		if json.Valid(previous) && json.Unmarshal(previous, old.Interface()) == nil {
			if err = atomicWriteJSONBytes(path+".last-good", previous); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return atomicWriteJSONBytes(path, data)
}

// A unique same-directory temp file avoids concurrent writers sharing one
// .tmp file. Flush contents before atomically replacing the original.
func atomicWriteJSONBytes(path string, data []byte) error {
	if path == "" {
		return fmt.Errorf("empty state path")
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
