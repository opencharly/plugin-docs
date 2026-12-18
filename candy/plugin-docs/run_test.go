package docs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"google.golang.org/grpc"
)

// runStream is the in-memory terminal stream a `run` call is served over: the frames the host
// sends, and the frames the plugin sends back.
type runStream struct {
	grpc.ServerStream
	frames []*pb.TerminalFrame
	sent   []*pb.TerminalFrame
}

func (f *runStream) Context() context.Context { return context.Background() }
func (f *runStream) Send(frame *pb.TerminalFrame) error {
	f.sent = append(f.sent, frame)
	return nil
}
func (f *runStream) Recv() (*pb.TerminalFrame, error) {
	if len(f.frames) == 0 {
		return nil, io.EOF
	}
	frame := f.frames[0]
	f.frames = f.frames[1:]
	return frame, nil
}

// runCall serves one `run` call carrying args and returns the streamed stdout, the streamed stderr
// and the exit status.
func runCall(t *testing.T, args []string) (stdout, stderr string, exit int) {
	t.Helper()
	id := strings.Repeat("a", 32)
	header, err := json.Marshal(map[string]any{
		"call_id":  id,
		"key":      "subcommand:docs",
		"project":  "sha256:" + strings.Repeat("b", 64),
		"deadline": "1m",
	})
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(map[string]any{"config": map[string]any{"args": args}})
	if err != nil {
		t.Fatal(err)
	}
	stream := &runStream{frames: []*pb.TerminalFrame{{HeaderJson: header, CallId: id, InputJson: input}}}
	if err := (server{}).Run(stream); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var out, errb strings.Builder
	exit = -1
	for _, frame := range stream.sent {
		var arm struct {
			Chunk *struct {
				Stream string `json:"stream"`
				Data   string `json:"data"`
			} `json:"chunk"`
			Exit *struct {
				Status int `json:"exit_status"`
			} `json:"exit"`
		}
		if err := json.Unmarshal(frame.GetStreamJson(), &arm); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if arm.Chunk != nil {
			data, derr := base64.StdEncoding.DecodeString(arm.Chunk.Data)
			if derr != nil {
				t.Fatalf("decode %s: %v", arm.Chunk.Stream, derr)
			}
			if arm.Chunk.Stream == "stdout" {
				out.Write(data)
			} else {
				errb.Write(data)
			}
		}
		if arm.Exit != nil {
			exit = arm.Exit.Status
		}
	}
	return out.String(), errb.String(), exit
}

// TestMetaAdvertisesTheSubcommand pins the capability the plugin serves: the one word `docs` of
// the `subcommand` role.
func TestMetaAdvertisesTheSubcommand(t *testing.T) {
	caps, err := NewMeta().Describe(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	var keys []string
	for _, c := range caps.GetProvided() {
		keys = append(keys, c.GetClass()+":"+c.GetWord())
	}
	if len(keys) != 1 || keys[0] != "subcommand:docs" {
		t.Fatalf("capabilities = %v, want [subcommand:docs]", keys)
	}
}

// TestRunStreamsUsageErrorAndExit proves the `run` row end to end: an unknown subcommand streams
// the parser's diagnostic on stderr and closes the stream with a non-zero exit status, never an
// RPC error — the same status CliMain returns for the same tokens.
//
// FAILS WITHOUT THE CHANGE: the retired provider served no `run` row at all.
func TestRunStreamsUsageErrorAndExit(t *testing.T) {
	_, stderr, exit := runCall(t, []string{"no-such-subcommand"})
	if exit == 0 {
		t.Fatalf("exit status = 0 for an unknown subcommand; stderr=%q", stderr)
	}
	if !strings.Contains(stderr, "charly docs:") {
		t.Fatalf("stderr = %q, want the parser's `charly docs:` diagnostic", stderr)
	}
	if want := CliMain([]string{"no-such-subcommand"}); exit != want {
		t.Fatalf("run row exit = %d, CliMain exit = %d: the two placements must agree", exit, want)
	}
}

// TestRunGeneratesIntoOut proves the generator runs through the `run` row: over the hermetic
// fixture project and corpus `generate` writes the site under --out and exits 0, its progress line
// streamed back on stdout — the same site generate() writes when called directly.
func TestRunGeneratesIntoOut(t *testing.T) {
	root := fixtureProjectRoot(t)
	base := t.TempDir()
	out := filepath.Join(base, "src", "content", "docs")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "astro.config.mjs"), []byte(astroConfig()), 0o644); err != nil {
		t.Fatal(err)
	}
	seedHandAuthoredPages(t, out)
	plugins := fixtureMarketplaceDir(t)

	stdout, stderr, exit := runCall(t, []string{"generate", "--out", out, "--root", root, "--plugins", plugins, "--narrative", root})
	if exit != 0 {
		t.Fatalf("generate exit = %d; stderr=%q", exit, stderr)
	}
	if !strings.Contains(stdout, "charly docs:") {
		t.Fatalf("stdout = %q, want the generator's progress line streamed back", stdout)
	}
	if !fileExists(filepath.Join(out, "reference")) {
		t.Fatalf("generate wrote no reference tree under --out")
	}
}
