// Package docs is the charly plugin housing the `charly docs …` CLI — the generator that
// renders the opencharly.ai documentation site's REFERENCE half from this repo's canonical
// sources (the umbrella's root documents, the marketplace's skill corpus, every candy/box
// charly.yml, and every plugin candy's `plugin:` block + CUE schema).
//
// subcommand:docs — `charly docs generate`. The plugin serves the one `run` row of the method
// table: the first terminal frame carries `#RunInput{config}` with `{"args": [...]}`, the
// generator runs, its stdout and stderr stream back as chunks, and the exit status follows. The
// same server is served out-of-process by cmd/serve; the generator is a dev-time tool and is not
// compiled into charly, so the out-of-process placement is the one it ships in, and CliMain is
// the direct CLI-mode entry of that binary.
//
// The generator is SELF-CONTAINED — it reads files and writes markdown, and reaches no host row —
// which is what makes either placement free. It reads DECLARATIVE sources rather than charly's
// assembled CLI model: the host's Kong grammar renders every dynamic command word with a generic
// stub description, the depth-1 `--help` is intercepted by the host, and plugin-served help comes
// in at least three mutually incompatible formats, so parsing those would be exactly the fragile
// shim C5 forbids. Every fact the site needs is already declared: `plugin.providers`, the
// per-plugin schema/*.cue, and each candy's description:.
package docs

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

//go:embed schema/*.cue
var schemaFS embed.FS

// NewMeta returns the describe half of this plugin's CharlyServer: its subcommand capability and
// its self-contained CUE schema (schema/docs.cue), via sdk.NewMeta → BuildCapabilities. There is
// no schema-less plugin: the schema is the uniform surface every plugin presents, even where a
// command's args are pass-through CLI tokens rather than a structured input.
func NewMeta() *sdk.Meta {
	return sdk.NewMeta([]sdk.ProvidedCapability{{Class: "subcommand", Word: "docs"}}, schemaFS)
}

// server serves the one `run` row this plugin provides. sdk.Meta answers `describe` and embeds
// pb.UnimplementedCharlyServer, so every row this plugin does not serve refuses loudly.
type server struct{ *sdk.Meta }

// NewServer is the plugin's CharlyServer: the one constructor cmd/serve passes to transport.Main.
func NewServer() pb.CharlyServer { return server{NewMeta()} }

// Run answers the `run` row for subcommand:docs: the first terminal frame carries
// `#RunInput{config}` with `{"args": [...]}`, the generator runs with its stdout and stderr
// streamed back as chunks, and the exit status closes the stream.
func (server) Run(stream pb.Charly_RunServer) error {
	call, err := sdk.ReceiveTerminalCall(stream)
	if err != nil {
		return err
	}
	if len(call.Input()) == 0 {
		return fmt.Errorf("docs: missing #RunInput")
	}
	var runIn spec.RunInput
	if err := json.Unmarshal(call.Input(), &runIn); err != nil {
		return fmt.Errorf("docs: decode #RunInput: %w", err)
	}
	if err := sdk.ValidateGenerated("#RunInput", runIn); err != nil {
		return fmt.Errorf("docs: invalid #RunInput: %w", err)
	}
	var cfg struct {
		Args []string `json:"args"`
	}
	if raw, err := json.Marshal(runIn.Config); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	callID := string(call.Header().CallID)
	exit, err := runStreamed(stream, callID, cfg.Args)
	if err != nil {
		return err
	}
	arm, err := json.Marshal(map[string]any{"exit": map[string]any{"exit_status": exit}})
	if err != nil {
		return fmt.Errorf("docs: encode exit frame: %w", err)
	}
	return stream.Send(&pb.TerminalFrame{StreamJson: arm, CallId: callID})
}

// runStreamed runs the generator with this process's stdout and stderr redirected into the run
// stream and returns its exit status.
func runStreamed(stream pb.Charly_RunServer, callID string, args []string) (int, error) {
	outR, outW, err := os.Pipe()
	if err != nil {
		return 0, fmt.Errorf("docs: stdout pipe: %w", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outR.Close()
		_ = outW.Close()
		return 0, fmt.Errorf("docs: stderr pipe: %w", err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW
	var wg sync.WaitGroup
	for name, r := range map[string]*os.File{"stdout": outR, "stderr": errR} {
		wg.Add(1)
		go func(name string, r *os.File) {
			defer wg.Done()
			buf := make([]byte, 32*1024)
			for {
				n, rerr := r.Read(buf)
				if n > 0 {
					writeChunk(stream, callID, name, buf[:n])
				}
				if rerr != nil {
					return
				}
			}
		}(name, r)
	}
	code := dispatchDocsCLI(args)
	os.Stdout, os.Stderr = oldOut, oldErr
	_ = outW.Close()
	_ = errW.Close()
	wg.Wait()
	_ = outR.Close()
	_ = errR.Close()
	return code, nil
}

// writeChunk sends one stdout or stderr chunk of the run stream.
func writeChunk(stream pb.Charly_RunServer, callID, name string, data []byte) {
	arm, _ := json.Marshal(map[string]any{"chunk": map[string]any{
		"stream": name,
		"data":   base64.StdEncoding.EncodeToString(data),
	}})
	_ = stream.Send(&pb.TerminalFrame{StreamJson: arm, CallId: callID})
}

// CliMain is the direct CLI-mode entry (charly fork/execs the binary with the pass-through tokens
// after `charly docs`). It runs the same dispatch as the `run` row.
func CliMain(args []string) int { return dispatchDocsCLI(args) }
