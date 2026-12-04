// Package chainprobe uses a separate process for draft proxy chain probes.
package chainprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/core/logger"
)

// Command is the application's internal chain probe entry point.
const Command = "--chain-probe"

// Request configures one isolated probe.
type Request struct {
	// Plan holds the compiled draft and its dependencies.
	Plan chains.ProbePlan
	// HomeDir resolves the subscription's already cached providers.
	HomeDir string
	// WorkDir holds the probe process's private core state.
	WorkDir string
	// Selections contains the entry groups' known selections.
	Selections map[string]string
	// URL is the endpoint used to verify the full route and its prefixes.
	URL string
	// TimeoutMS bounds each network attempt.
	TimeoutMS int
}

// Result reports end-to-end latency or the first prefix that failed verification.
type Result struct {
	// DelayMS includes connection setup and the HTTP response through every hop.
	DelayMS int
	// FailedHop is the one-based index of the first failed prefix, or zero.
	FailedHop int
	// Detail is the diagnostic from the failed attempt.
	Detail string
	// EntryMember names the node chosen by the entry group, when available.
	EntryMember string
}

// response distinguishes probe results from errors that prevented setup.
type response struct {
	// Result contains the measurement or the failing prefix.
	Result Result
	// Error describes a failure before a prefix could be tested.
	Error string
}

// Run starts the isolated process and collects its result.
func Run(ctx context.Context, req Request) (Result, error) {
	exe, err := os.Executable()
	if err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp("", "myclash-chain-probe-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)
	req.WorkDir = dir
	payload, err := json.Marshal(req)
	if err != nil {
		return Result{}, err
	}
	deadline := 10*time.Second + time.Duration(len(req.Plan.Targets))*time.Duration(req.TimeoutMS)*time.Millisecond
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, Command) //nolint:gosec // executable is the current app
	cmd.Stdin = bytes.NewReader(payload)
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if err != nil {
		return Result{}, fmt.Errorf("链路测试进程退出: %w", err)
	}
	var resp response
	if err := json.Unmarshal(data, &resp); err != nil {
		return Result{}, fmt.Errorf("读取链路测试结果: %w", err)
	}
	if resp.Error != "" {
		return Result{}, fmt.Errorf("%s", resp.Error)
	}
	return resp.Result, nil
}

// Serve handles a single request before application or core initialization.
func Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	var req Request
	if err := json.NewDecoder(io.LimitReader(in, 64<<20)).Decode(&req); err != nil {
		return err
	}
	result, err := probe(ctx, req)
	resp := response{Result: result}
	if err != nil {
		resp.Error = logger.Sanitize(err.Error())
	}
	return json.NewEncoder(out).Encode(resp)
}
