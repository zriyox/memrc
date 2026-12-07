package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/zriyox/memrc/internal/run"
)

// hookTrust asks a Codex app server about its hooks: command to trust status.
func hookTrust(ctx context.Context, program, codexHome string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c := run.Hidden(exec.CommandContext(ctx, program, "app-server"))
	// The folder codex is in has to be on its PATH: installed with npm, it's a
	// script that needs the node next to it.
	c.Env = append(os.Environ(), "CODEX_HOME="+codexHome, "PATH="+filepath.Dir(program)+string(os.PathListSeparator)+os.Getenv("PATH"))
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	defer func() {
		c.Process.Kill()
		c.Wait()
	}()
	for _, m := range []any{
		map[string]any{"id": 1, "method": "initialize", "params": map[string]any{
			"clientInfo": map[string]string{"name": "memrc", "title": "memrc", "version": "0"}}},
		map[string]any{"method": "initialized"},
		map[string]any{"id": 2, "method": "hooks/list", "params": map[string]any{"cwds": []string{codexHome}}},
	} {
		line, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		if _, err := fmt.Fprintf(in, "%s\n", line); err != nil {
			return nil, err
		}
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 16<<20)
	for lines.Scan() {
		if status, done, err := readTrust(lines.Bytes()); done {
			return status, err
		}
	}
	return nil, errors.New("Codex didn't answer")
}

// readTrust picks the answer we're waiting for out of everything Codex says.
func readTrust(line []byte) (status map[string]string, done bool, err error) {
	var m struct {
		ID     json.RawMessage
		Error  *struct{ Message string }
		Result struct {
			Data []struct {
				Hooks []struct{ Command, TrustStatus string }
			}
		}
	}
	if json.Unmarshal(line, &m) != nil || string(m.ID) != "2" {
		return nil, false, nil
	}
	if m.Error != nil {
		return nil, true, errors.New("this version of Codex can't list its hooks")
	}
	status = map[string]string{}
	for _, d := range m.Result.Data {
		for _, h := range d.Hooks {
			status[h.Command] = h.TrustStatus
		}
	}
	return status, true, nil
}
